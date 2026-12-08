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
	"github.com/resetinging/njust-schedule/internal/security"
	"github.com/resetinging/njust-schedule/internal/session"
	"github.com/resetinging/njust-schedule/internal/store"
)

func TestScheduleLookupUsesAuditCatalog(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	crypto, err := security.New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	manager, err := session.NewManager(time.Hour, 10, "", crypto)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	token, err := manager.Add(context.Background(), &session.Session{
		StudentID: "924101960000", StudentName: "测试用户", AccountType: "undergraduate", Role: "student",
	})
	if err != nil {
		t.Fatal(err)
	}
	repository := store.New(db)
	server := &Server{
		store: repository, sessions: manager, rates: map[string][]time.Time{},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM audit_courses WHERE semester=?")).
		WithArgs("2026-2027-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1200))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT v FROM settings WHERE k=?")).
		WithArgs("audit_catalog_at:2026-2027-1").
		WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow("1764664800"))
	mock.ExpectQuery("FROM audit_courses WHERE semester=\\? AND FIND_IN_SET").
		WithArgs("2026-2027-1", "张三", 2000).
		WillReturnRows(sqlmock.NewRows([]string{
			"course_name", "class_info", "teacher", "classroom", "day_of_week", "start_period", "end_period", "weeks",
		}).AddRow("高等数学", "01班", "张三", "Ⅰ-A101", 1, 1, 2, "1-16"))
	request := httptest.NewRequest(http.MethodGet,
		"/api/schedule-lookup?type=teacher&value=%E5%BC%A0%E4%B8%89&semester=2026-2027-1", nil)
	request.Header.Set(tokenHeader, token)
	recorder := httptest.NewRecorder()

	server.scheduleLookup(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err = json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["pending"] != false || payload["count"] != float64(1) || payload["source"] != "audit_catalog" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	entries, _ := payload["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("entries=%#v", payload["entries"])
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
