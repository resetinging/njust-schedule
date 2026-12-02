package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/resetinging/njust-schedule/internal/jwc"
)

func TestErrorResponseContract(t *testing.T) {
	recorder := httptest.NewRecorder()
	recorder.Header().Set("X-Request-ID", "rid-test")
	writeError(recorder, http.StatusBadGateway, "上游失败")

	var payload struct {
		Success   bool   `json:"success"`
		Code      string `json:"code"`
		Message   string `json:"message"`
		Retryable bool   `json:"retryable"`
		RID       string `json:"rid"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Success || payload.Code != "UPSTREAM_ERROR" || payload.Message != "上游失败" ||
		!payload.Retryable || payload.RID != "rid-test" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	if recorder.Header().Get("X-Error-Code") != "UPSTREAM_ERROR" {
		t.Fatalf("missing X-Error-Code header: %#v", recorder.Header())
	}
}

func TestClassifyJWCError(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		status    int
		code      string
		retryable bool
	}{
		{"session", jwc.ErrSessionExpired, http.StatusUnauthorized, errorCodeJWCSessionExpired, false},
		{"captcha", jwc.ErrCaptchaRequired, http.StatusUnauthorized, errorCodeJWCCaptchaRequired, false},
		{"credentials", jwc.ErrInvalidCredentials, http.StatusUnauthorized, "JWC_LOGIN_FAILED", false},
		{"login page", jwc.ErrLoginPageUnavailable, http.StatusBadGateway, errorCodeJWLoginPage, true},
		{"busy", errJWCConcurrencyLimit, http.StatusServiceUnavailable, errorCodeJWCBusy, true},
		{"timeout", context.DeadlineExceeded, http.StatusGatewayTimeout, errorCodeJWTimeout, true},
		{"cancel", context.Canceled, statusClientClosedRequest, errorCodeJWCCancelled, false},
		{"http", &jwc.HTTPStatusError{Status: http.StatusForbidden, Message: "拒绝"}, http.StatusForbidden, errorCodeJWHTTPStatus, false},
		{"bad response", jwc.ErrBadResponse, http.StatusBadGateway, errorCodeJWBadResponse, true},
		{"database", &mysql.MySQLError{Number: 1205, Message: "lock wait timeout"}, http.StatusInternalServerError, errorCodeDataStore, true},
		{"network", &net.DNSError{Err: "dns failed", Name: "example.invalid"}, http.StatusBadGateway, errorCodeJWNetwork, true},
		{"unknown", io.ErrUnexpectedEOF, http.StatusBadGateway, errorCodeJWUpstream, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := classifyJWCError(test.err, "教务请求失败")
			if spec.Status != test.status || spec.Code != test.code || spec.Retryable != test.retryable {
				t.Fatalf("spec=%#v", spec)
			}
		})
	}
}

func TestWriteJWCErrorWritesStandardPayload(t *testing.T) {
	server := &Server{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	request := httptest.NewRequest(http.MethodGet, "/api/exams", nil)
	request.Header.Set("X-Request-ID", "rid-jwc")
	recorder := httptest.NewRecorder()
	recorder.Header().Set("X-Request-ID", "rid-jwc")
	server.writeJWCError(recorder, request, jwc.ErrSessionExpired, "获取考试失败")

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["code"] != errorCodeJWCSessionExpired || payload["rid"] != "rid-jwc" ||
		payload["retryable"] != false {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestSafeErrorSummaryRemovesURL(t *testing.T) {
	got := safeErrorSummary(io.ErrUnexpectedEOF)
	if got == "" {
		t.Fatal("missing summary")
	}
	if got := safeErrorSummary(&net.DNSError{Err: "failed https://example.com/path?secret=value"}); got == "" || got == "failed https://example.com/path?secret=value" {
		t.Fatalf("URL was not sanitized: %q", got)
	}
}
