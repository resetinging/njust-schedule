package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/resetinging/njust-schedule/internal/config"
	"github.com/resetinging/njust-schedule/internal/store"
)

func TestAdminMaterialSourceStatsIsAggregateOnly(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT TRIM\\(student_id\\),k,COALESCE\\(v,''\\).*FROM user_settings").
		WillReturnRows(sqlmock.NewRows([]string{"student_id", "k", "v"}).
			AddRow("924100000001", "profile", `{"base":{"college":"计算机学院","major":"计算机类"}}`).
			AddRow("924100000001", "programme", `{"courses":[{"code":"001","name":"编译原理","dept":"计算机学院"}]}`))

	server := &Server{
		cfg:   config.Config{SessionKey: make([]byte, 32), AdminPassword: "secret"},
		store: store.New(db), logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/admin/material-source-stats", nil)
	request.Header.Set("X-Admin-Token", server.issueAdminToken())
	request.Header.Set("X-Request-ID", "material-source-test")
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if strings.Contains(body, "924100000001") || strings.Contains(body, `"student_id"`) ||
		strings.Contains(body, `"name":"`+"924100000001") {
		t.Fatalf("aggregate response leaked identity: %s", body)
	}
	var payload struct {
		Success bool                      `json:"success"`
		Stats   store.MaterialSourceStats `json:"stats"`
	}
	if err = json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || payload.Stats.Users != 1 || len(payload.Stats.Courses) != 1 ||
		payload.Stats.Courses[0].Name != "编译原理" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}
