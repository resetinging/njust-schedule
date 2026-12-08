package httpapi

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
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

func TestPublicSplashAdReturnsImagePath(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT enabled,button_text").
		WillReturnRows(sqlmock.NewRows([]string{
			"enabled", "button_text", "button_target", "duration_seconds",
			"image_mime", "image_updated_at", "updated_at", "has_image",
		}).AddRow(true, "进入首页看看", "schedule", 5, "image/png",
			"2026-12-09 10:00:00", "2026-12-09 10:00:00", true))
	server := &Server{
		store: store.New(db), logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	recorder := httptest.NewRecorder()
	server.splashAd(recorder, httptest.NewRequest(http.MethodGet, "/api/splash", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`"enabled":true`, `"button_text":"进入首页看看"`,
		`"button_target":"schedule"`, `"duration_seconds":5`,
		`"/api/splash/image?v=`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
}

func TestAdminUploadSplashImagePersistsPNG(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 320, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.RGBA{R: 12, G: 36, B: 72, A: 255})
		}
	}
	if err = png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec("INSERT INTO app_splash_ad").
		WithArgs("image/png", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT enabled,button_text").
		WillReturnRows(sqlmock.NewRows([]string{
			"enabled", "button_text", "button_target", "duration_seconds",
			"image_mime", "image_updated_at", "updated_at", "has_image",
		}).AddRow(false, "进入首页看看", "schedule", 5, "image/png",
			"2026-12-09 10:00:00", "2026-12-09 10:00:00", true))
	server := &Server{
		store: store.New(db),
		cfg: config.Config{
			SessionKey: make([]byte, 32),
		},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	request := httptest.NewRequest(http.MethodPost, "/api/admin/splash/image", bytes.NewReader(raw.Bytes()))
	request.Header.Set("Content-Type", "image/png")
	request.Header.Set("X-Admin-Token", server.issueAdminToken())
	recorder := httptest.NewRecorder()
	server.adminUploadSplashAdImage(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"has_image":true`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
