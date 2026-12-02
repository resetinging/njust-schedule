package httpapi

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/resetinging/njust-schedule/internal/config"
)

func TestCoalesceLoginSharesConcurrentUpstreamLogin(t *testing.T) {
	server := &Server{cfg: config.Config{JWCRequestTimeout: time.Second}}
	var calls int32
	entered := make(chan struct{})
	release := make(chan struct{})
	login := func(context.Context) (map[string]any, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(entered)
		}
		<-release
		return map[string]any{"token": "shared-token", "success": true}, nil
	}

	const waiters = 8
	start := make(chan struct{})
	results := make(chan map[string]any, waiters)
	errs := make(chan error, waiters)
	var owners int32
	var ready sync.WaitGroup
	ready.Add(waiters)
	for i := 0; i < waiters; i++ {
		go func() {
			ready.Done()
			<-start
			payload, err, owner := server.coalesceLogin(context.Background(), "sid:password-hash", login)
			if owner {
				atomic.AddInt32(&owners, 1)
			}
			results <- payload
			errs <- err
		}()
	}
	ready.Wait()
	close(start)
	<-entered
	time.Sleep(20 * time.Millisecond)
	close(release)

	for i := 0; i < waiters; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		if token := (<-results)["token"]; token != "shared-token" {
			t.Fatalf("token=%v", token)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream login calls=%d, want 1", got)
	}
	if got := atomic.LoadInt32(&owners); got != 1 {
		t.Fatalf("flight owners=%d, want 1", got)
	}
}
