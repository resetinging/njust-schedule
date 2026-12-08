package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/resetinging/njust-schedule/internal/authn"
	"github.com/resetinging/njust-schedule/internal/security"
	"github.com/resetinging/njust-schedule/internal/session"
	"github.com/resetinging/njust-schedule/internal/store"
)

func testServerAuth(t *testing.T) (*Server, sqlmock.Sqlmock, *security.Crypto) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	crypto, err := security.New(bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatal(err)
	}
	repository := store.New(db)
	return &Server{
		auth:   authn.New(repository, crypto, 30*24*time.Hour, 24*time.Hour),
		store:  repository,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		rates:  map[string][]time.Time{},
	}, mock, crypto
}

func TestResumeSessionRejectsUnknownRecoveryToken(t *testing.T) {
	server, mock, _ := testServerAuth(t)
	const sid = "924101960000"
	mock.ExpectQuery(regexp.QuoteMeta("SELECT v FROM user_settings WHERE student_id=? AND k=?")).
		WithArgs(sid, "session_recovery").
		WillReturnRows(sqlmock.NewRows([]string{"v"}))
	body := `{"student_id":"924101960000","recovery_token":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	request := httptest.NewRequest(http.MethodPost, "/api/resume-session", bytes.NewBufferString(body))
	recorder := httptest.NewRecorder()

	server.resumeSession(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["code"] != "SESSION_RECOVERY_INVALID" {
		t.Fatalf("code = %v, body = %s", result["code"], recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLogoutRevokesDeviceRecoveryButKeepsCredential(t *testing.T) {
	server, mock, crypto := testServerAuth(t)
	manager, err := session.NewManager(time.Hour, 10, "", crypto)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	server.sessions = manager
	const sid = "924101960000"
	token, err := manager.Add(context.Background(), &session.Session{
		StudentID: sid, StudentName: "测试用户", AccountType: "undergraduate", Role: "student",
	})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM user_settings WHERE student_id=? AND k=?")).
		WithArgs(sid, "session_recovery").
		WillReturnResult(sqlmock.NewResult(0, 1))
	request := httptest.NewRequest(http.MethodPost, "/api/logout", bytes.NewBufferString(`{}`))
	request.Header.Set(tokenHeader, token)
	recorder := httptest.NewRecorder()

	server.logout(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["recovery_revoked"] != true || result["credential_retained"] != true {
		t.Fatalf("unexpected logout payload: %#v", result)
	}
	if _, ok := manager.Get(context.Background(), token); ok {
		t.Fatal("logout did not delete the active token")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
