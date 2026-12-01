package httpapi

import (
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

func TestPublicCampusServicesContract(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM campus_services").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id,COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "category", "provider_name", "title", "summary", "details", "audience",
			"price_label", "campus_scope", "qualification_note", "contact_type",
			"contact_value", "contact_note", "secondary_contact_type",
			"secondary_contact_value", "sponsored", "verified", "enabled",
			"priority", "start_at", "end_at", "offer_plans",
		}).AddRow(
			"campus-1", "exam", "培训机构", "考研咨询", "公开摘要", "详情只在详情接口返回",
			"在校生", "价格面议", "all", "已核验", "wechat", "njust_service",
			"添加请注明校园服务", "", "", true, true, true, 20, "2026-11-01", "", "[]",
		))
	server := &Server{
		store: store.New(db), logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/campus-services?category=exam", nil)
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, expected := range []string{`"success":true`, `"id":"campus-1"`, `"sponsored":true`, `"total":1`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
	if strings.Contains(body, `"verified"`) || strings.Contains(body, `"enabled"`) {
		t.Fatalf("public payload leaked admin fields: %s", body)
	}
	if strings.Contains(body, "详情只在详情接口返回") {
		t.Fatalf("public list should omit full details: %s", body)
	}
	if strings.Contains(body, "njust_service") || strings.Contains(body, `"contact_value"`) {
		t.Fatalf("public list should omit contact fields: %s", body)
	}
	if strings.Contains(body, `"offer_plans"`) {
		t.Fatalf("public list should omit offer plans: %s", body)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicCampusServiceDetailIncludesContact(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT id,COALESCE").
		WithArgs("campus-1", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "category", "provider_name", "title", "summary", "details", "audience",
			"price_label", "campus_scope", "qualification_note", "contact_type",
			"contact_value", "contact_note", "secondary_contact_type",
			"secondary_contact_value", "sponsored", "verified", "enabled",
			"priority", "start_at", "end_at", "offer_plans",
		}).AddRow(
			"campus-1", "operator", "通信服务", "校园电话卡", "公开摘要", "完整详情",
			"在校生", "价格面议", "all", "已核验", "qq", "12345678",
			"添加请注明校园服务", "wechat", "njust_service", true, true, true, 20, "2026-11-01", "",
			`[{"title":"40套餐","data_label":"80G 全国流量","broadband_label":"宿舍宽带","benefits":[]}]`,
		))
	server := &Server{
		store: store.New(db), logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/campus-services/campus-1", nil)
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`"contact_type":"qq"`, `"contact_value":"12345678"`,
		`"secondary_contact_type":"wechat"`, `"secondary_contact_value":"njust_service"`,
		`"contact_note":"添加请注明校园服务"`, `"details":"完整详情"`,
		`"offer_plans":[{"title":"40套餐","data_label":"80G 全国流量","broadband_label":"宿舍宽带","benefits":[]}]`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicCampusServicesRejectsUnknownCategory(t *testing.T) {
	server := &Server{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/campus-services?category=unknown", nil)
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestAdminSaveCampusServicesValidatesBeforeWriting(t *testing.T) {
	server := &Server{
		cfg: config.Config{
			SessionKey:    make([]byte, 32),
			AdminPassword: "secret",
		},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	payload := `{"services":[{"id":"campus-1","category":"exam","provider_name":"机构","title":"咨询","summary":"摘要","price_label":"面议","campus_scope":"all","contact_type":"wechat","contact_value":"njust_service","enabled":true,"verified":false,"start_date":"2026-11-24"}]}`
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/admin/campus-services", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Admin-Token", server.issueAdminToken())
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "完成审核") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCampusServiceLeadEndpointDisabled(t *testing.T) {
	server := &Server{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodPost, "/api/campus-services/campus-1/leads",
		strings.NewReader(`{"contact_type":"phone","contact":"13800138000"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	testHandler(t, server).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusGone || !strings.Contains(recorder.Body.String(), "直接联系") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
