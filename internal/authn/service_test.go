package authn

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/resetinging/njust-schedule/internal/security"
	"github.com/resetinging/njust-schedule/internal/store"
)

func TestPersistentSessionRejectsFutureTimestamp(t *testing.T) {
	testPersistentSessionValidity(t, time.Now().Add(time.Hour), false)
}

func TestPersistentSessionAcceptsCurrentTimestamp(t *testing.T) {
	testPersistentSessionValidity(t, time.Now().Add(-time.Minute), true)
}

func TestPersistentSessionRejectsExpiredTimestamp(t *testing.T) {
	testPersistentSessionValidity(t, time.Now().Add(-31*24*time.Hour), false)
}

func TestRecoverySessionValidity(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		supplied  string
		expiresAt time.Time
		want      bool
	}{
		{name: "valid", token: "recovery-token", supplied: "recovery-token", expiresAt: time.Now().Add(time.Hour), want: true},
		{name: "wrong token", token: "recovery-token", supplied: "other-token", expiresAt: time.Now().Add(time.Hour), want: false},
		{name: "expired", token: "recovery-token", supplied: "recovery-token", expiresAt: time.Now().Add(-time.Second), want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			crypto, err := security.New(bytes.Repeat([]byte{3}, 32))
			if err != nil {
				t.Fatal(err)
			}
			const sid = "924101960000"
			value := recoverySession{
				Digest:    recoveryDigest(test.token),
				CreatedAt: time.Now().Add(-time.Minute).Unix(),
				ExpiresAt: test.expiresAt.Unix(),
			}
			blob, err := crypto.Encrypt(sid, value)
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT v FROM user_settings WHERE student_id=? AND k=?")).
				WithArgs(sid, recoverySessionKey).
				WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(blob))
			service := New(store.New(db), crypto, 30*24*time.Hour, 24*time.Hour)
			if got := service.VerifyRecoverySession(context.Background(), sid, test.supplied); got != test.want {
				t.Fatalf("VerifyRecoverySession() = %v, want %v", got, test.want)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIssueRecoverySessionCreatesOpaqueToken(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	crypto, err := security.New(bytes.Repeat([]byte{4}, 32))
	if err != nil {
		t.Fatal(err)
	}
	const sid = "924101960000"
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO user_settings")).
		WithArgs(sid, recoverySessionKey, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	service := New(store.New(db), crypto, 30*24*time.Hour, 24*time.Hour)
	token, expiresAt, err := service.IssueRecoverySession(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 32 {
		t.Fatalf("recovery token is too short: %d", len(token))
	}
	if expiresAt <= time.Now().Unix() {
		t.Fatalf("recovery token expiry = %d", expiresAt)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func testPersistentSessionValidity(t *testing.T, timestamp time.Time, want bool) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	crypto, err := security.New(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	const sid = "924101960000"
	value := store.PersistentSession{
		Timestamp: timestamp.Unix(),
		Cookies:   []store.Cookie{{Name: "JSESSIONID", Value: "value", Domain: "bkjw.njust.edu.cn", Path: "/"}},
	}
	blob, err := crypto.Encrypt(sid, value)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT v FROM user_settings WHERE student_id=? AND k=?")).
		WithArgs(sid, persistentSessionKey).
		WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(blob))

	service := New(store.New(db), crypto, 30*24*time.Hour, 24*time.Hour)
	if _, ok := service.PersistentSession(context.Background(), sid); ok != want {
		t.Fatalf("PersistentSession() valid = %v, want %v", ok, want)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
