package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/resetinging/njust-schedule/internal/jwc"
)

const (
	statusClientClosedRequest = 499

	errorCodeJWCBusy            = "JWC_BUSY"
	errorCodeJWCSessionExpired  = "JWC_SESSION_EXPIRED"
	errorCodeJWCCaptchaRequired = "JWC_CAPTCHA_REQUIRED"
	errorCodeJWCCancelled       = "CLIENT_CANCELLED"
	errorCodeJWTimeout          = "JWC_UPSTREAM_TIMEOUT"
	errorCodeJWNetwork          = "JWC_UPSTREAM_NETWORK"
	errorCodeJWHTTPStatus       = "JWC_UPSTREAM_HTTP"
	errorCodeJWBadResponse      = "JWC_BAD_RESPONSE"
	errorCodeJWLoginPage        = "JWC_LOGIN_PAGE_UNAVAILABLE"
	errorCodeJWUpstream         = "JWC_UPSTREAM_ERROR"
	errorCodeDataStore          = "DATA_STORE_ERROR"
)

var errorURLPattern = regexp.MustCompile(`https?://[^\s]+`)
var errJWCConcurrencyLimit = errors.New("教务请求并发繁忙")

type errorSpec struct {
	Status         int
	Code           string
	Message        string
	Retryable      bool
	UpstreamStatus int
}

func classifyJWCError(err error, fallback string) errorSpec {
	if fallback == "" {
		fallback = "教务请求失败，请稍后重试"
	}
	switch {
	case errors.Is(err, jwc.ErrSessionExpired):
		return errorSpec{Status: http.StatusUnauthorized, Code: errorCodeJWCSessionExpired, Message: "教务会话已失效，请重新登录"}
	case errors.Is(err, jwc.ErrCaptchaRequired):
		return errorSpec{Status: http.StatusUnauthorized, Code: errorCodeJWCCaptchaRequired, Message: "智慧理工要求验证码，请改用二维码登录"}
	case errors.Is(err, jwc.ErrInvalidCredentials):
		return errorSpec{Status: http.StatusUnauthorized, Code: "JWC_LOGIN_FAILED", Message: "智慧理工账号或密码错误", Retryable: false}
	case errors.Is(err, jwc.ErrLoginPageUnavailable):
		return errorSpec{Status: http.StatusBadGateway, Code: errorCodeJWLoginPage, Message: "智慧理工登录页暂不可用，请稍后重试", Retryable: true}
	case errors.Is(err, errJWCConcurrencyLimit):
		return errorSpec{Status: http.StatusServiceUnavailable, Code: errorCodeJWCBusy, Message: "教务请求繁忙，请稍后重试", Retryable: true}
	case errors.Is(err, context.DeadlineExceeded):
		return errorSpec{Status: http.StatusGatewayTimeout, Code: errorCodeJWTimeout, Message: "教务响应超时，请稍后重试", Retryable: true}
	case errors.Is(err, context.Canceled):
		return errorSpec{Status: statusClientClosedRequest, Code: errorCodeJWCCancelled, Message: "请求已取消"}
	}

	var statusErr *jwc.HTTPStatusError
	if errors.As(err, &statusErr) {
		status := statusErr.Status
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		if status >= 500 {
			status = http.StatusBadGateway
		}
		message := strings.TrimSpace(statusErr.Message)
		if message == "" {
			message = fallback
		}
		return errorSpec{
			Status: status, Code: errorCodeJWHTTPStatus, Message: message,
			Retryable: retryableStatus(status), UpstreamStatus: statusErr.Status,
		}
	}

	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return errorSpec{Status: http.StatusInternalServerError, Code: errorCodeDataStore, Message: "教务数据处理失败，请稍后重试", Retryable: true}
	}
	if errors.Is(err, jwc.ErrBadResponse) || looksLikeBadResponse(err) {
		return errorSpec{Status: http.StatusBadGateway, Code: errorCodeJWBadResponse, Message: "教务返回内容异常，请稍后重试", Retryable: true}
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return errorSpec{Status: http.StatusGatewayTimeout, Code: errorCodeJWTimeout, Message: "教务响应超时，请稍后重试", Retryable: true}
		}
		return errorSpec{Status: http.StatusBadGateway, Code: errorCodeJWNetwork, Message: "暂时无法连接教务，请稍后重试", Retryable: true}
	}

	return errorSpec{Status: http.StatusBadGateway, Code: errorCodeJWUpstream, Message: fallback, Retryable: true}
}

func looksLikeBadResponse(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	for _, marker := range []string{
		"解析为空", "内容为空", "未找到数据表格", "未找到 Form", "未找到表单",
		"格式异常", "解析失败", "页面未找到",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func (s *Server) writeJWCError(w http.ResponseWriter, r *http.Request, err error, fallback string) {
	spec := classifyJWCError(err, fallback)
	s.logJWCError(r, err, spec, fallback)
	w.Header().Set("X-Error-Detail-Logged", "1")
	writeErrorCode(w, spec.Status, spec.Code, spec.Message, spec.Retryable)
}

func (s *Server) logJWCError(r *http.Request, err error, spec errorSpec, operation string) {
	if s == nil || s.logger == nil {
		return
	}
	level := slog.LevelWarn
	if spec.Status == http.StatusUnauthorized {
		level = slog.LevelInfo
	} else if spec.Status == statusClientClosedRequest {
		level = slog.LevelDebug
	}
	attrs := []any{
		"rid", strings.TrimSpace(wHeader(r, "X-Request-ID")),
		"operation", operation,
		"code", spec.Code,
		"status", spec.Status,
		"retryable", spec.Retryable,
		"error", safeErrorSummary(err),
	}
	if sid := s.requestSIDPrefix(r); sid != "" {
		attrs = append(attrs, "sid_prefix", sid)
	}
	if spec.UpstreamStatus != 0 {
		attrs = append(attrs, "upstream_status", spec.UpstreamStatus)
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	s.logger.Log(ctx, level, "教务请求失败", attrs...)
}

func (s *Server) requestSIDPrefix(r *http.Request) string {
	if s == nil || s.sessions == nil || r == nil {
		return ""
	}
	if sess, ok := s.session(r); ok {
		return maskedSID(sess.StudentID)
	}
	return ""
}

func wHeader(r *http.Request, key string) string {
	if r == nil {
		return ""
	}
	return r.Header.Get(key)
}

func safeErrorSummary(err error) string {
	if err == nil {
		return ""
	}
	text := errorURLPattern.ReplaceAllString(err.Error(), "<url>")
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > 500 {
		runes := []rune(text)
		text = string(runes[:500]) + "…"
	}
	return text
}
