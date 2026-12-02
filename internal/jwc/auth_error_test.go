package jwc

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBody) Close() error             { return nil }

func response(request *http.Request, status int, body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: body, Request: request}
}

func TestLoginPropagatesCaptchaCheckReadFailure(t *testing.T) {
	loginPage := `<form id="pwdFromId" action="/authserver/login" method="post" enctype="application/x-www-form-urlencoded">
<input id="execution" name="execution" value="e1s1"><input id="lt" name="lt" value="LT-1"></form>
<input id="pwdEncryptSalt" value="1234567890123456">`
	client := New(nil)
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "checkNeedCaptcha") {
			return response(request, http.StatusOK, failingBody{}), nil
		}
		return response(request, http.StatusOK, io.NopCloser(strings.NewReader(loginPage))), nil
	})
	err := client.Login(t.Context(), "924101960000", "password")
	if err == nil || !strings.Contains(err.Error(), "读取验证码检查结果") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoginReadsPasswordSaltOutsideFormAndDetectsCaptcha(t *testing.T) {
	loginPage := `<form id="pwdFromId" action="/authserver/login" method="post" enctype="application/x-www-form-urlencoded">
<input id="execution" name="execution" value="e1s1"><input id="lt" name="lt" value=""></form>
<input id="pwdEncryptSalt" value="1234567890123456">`
	client := New(nil)
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "checkNeedCaptcha") {
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader(`{"isNeed":true}`))), nil
		}
		return response(request, http.StatusOK, io.NopCloser(strings.NewReader(loginPage))), nil
	})
	err := client.Login(t.Context(), "924101960000", "password")
	if !errors.Is(err, ErrCaptchaRequired) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFindPasswordLoginFormFallsBackFromExpectedID(t *testing.T) {
	doc, err := parseDocument([]byte(`
<form id="renamedLogin" action="/authserver/login" method="post">
  <input name="username"><input name="passwordText">
  <input name="execution" value="e1s1">
</form>`))
	if err != nil {
		t.Fatal(err)
	}
	if form := findPasswordLoginForm(doc); form.Length() != 1 {
		t.Fatal("password form fallback did not find the renamed form")
	}
}

func TestLoginRetriesTransientMissingForm(t *testing.T) {
	loginPage := `<html><head><title>访问提示</title></head><body>请稍后重试</body></html>`
	validPage := `<html><head><title>统一身份认证</title></head><body>
<form id="renamedLogin" action="/authserver/login" method="post">
  <input id="username" name="username">
  <input id="password" name="passwordText" type="password">
  <input id="execution" name="execution" value="e1s1">
  <input id="lt" name="lt" value="LT-1">
</form>
<input id="pwdEncryptSalt" value="1234567890123456">
</body></html>`
	getCount := 0
	client := New(nil)
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/authserver/login":
			getCount++
			if getCount == 1 {
				return response(request, http.StatusOK, io.NopCloser(strings.NewReader(loginPage))), nil
			}
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader(validPage))), nil
		case request.URL.Path == "/authserver/checkNeedCaptcha.htl":
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader(`{"isNeed":false}`))), nil
		case request.Method == http.MethodPost && request.URL.Path == "/authserver/login":
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader(
				`<span id="showErrorTip">密码错误</span>`))), nil
		default:
			t.Fatalf("unexpected request: %s %s", request.Method, request.URL)
			return nil, nil
		}
	})
	err := client.Login(t.Context(), "924101960000", "password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unexpected error: %v", err)
	}
	if getCount != 2 {
		t.Fatalf("login page GET count=%d, want 2", getCount)
	}
}

func TestStartQRClassifiesMissingFormAsLoginPageUnavailable(t *testing.T) {
	getCount := 0
	client := New(nil)
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method == http.MethodGet && request.URL.Path == "/authserver/login" {
			getCount++
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader(
				`<html><head><title>访问提示</title></head><body>请稍后重试</body></html>`))), nil
		}
		t.Fatalf("unexpected request: %s %s", request.Method, request.URL)
		return nil, nil
	})
	_, err := client.StartQR(t.Context())
	if !errors.Is(err, ErrLoginPageUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
	if getCount != 2 {
		t.Fatalf("QR login page GET count=%d, want 2", getCount)
	}
}

func TestFinishQRPropagatesIdentityFailure(t *testing.T) {
	client := New(nil)
	client.qrToken = "token"
	client.qrLoginURL = SSOLoginURL
	client.qrValues = url.Values{}
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "ehall2.njust.edu.cn" && request.URL.Path == "/getLoginUser" {
			return response(request, http.StatusOK, io.NopCloser(strings.NewReader("not-json"))), nil
		}
		finalRequest := request.Clone(request.Context())
		finalRequest.URL, _ = url.Parse("https://ehall2.njust.edu.cn/home")
		return response(finalRequest, http.StatusOK, io.NopCloser(strings.NewReader("ok"))), nil
	})
	err := client.FinishQR(t.Context())
	if err == nil || !strings.Contains(err.Error(), "识别扫码用户") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFinishQRPropagatesLoginBodyFailure(t *testing.T) {
	client := New(nil)
	client.qrToken = "token"
	client.qrLoginURL = SSOLoginURL
	client.qrValues = url.Values{}
	client.HTTP.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return response(request, http.StatusOK, failingBody{}), nil
	})
	err := client.FinishQR(t.Context())
	if err == nil || !strings.Contains(err.Error(), "读取二维码登录结果") {
		t.Fatalf("unexpected error: %v", err)
	}
}
