package store

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSplashAdConfigAndImage(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT enabled,button_text,button_target,duration_seconds")).
		WillReturnRows(sqlmock.NewRows([]string{
			"enabled", "button_text", "button_target", "duration_seconds",
			"image_mime", "image_updated_at", "updated_at", "has_image",
		}).AddRow(true, "查看活动", "feature", 6, "image/png", "2026-12-09 10:00:00", "2026-12-09 10:00:00", true))
	item, err := New(db).SplashAd(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !item.Enabled || item.ButtonText != "查看活动" || item.ButtonTarget != "feature" ||
		item.DurationSeconds != 6 || !item.HasImage {
		t.Fatalf("unexpected splash: %+v", item)
	}

	mock.ExpectExec("INSERT INTO app_splash_ad").
		WithArgs(true, "立即查看", "profile", 8).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err = New(db).SaveSplashAdConfig(
		context.Background(), true, "立即查看", "profile", 8,
	); err != nil {
		t.Fatal(err)
	}

	mock.ExpectExec("INSERT INTO app_splash_ad").
		WithArgs("image/png", []byte("png")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err = New(db).SetSplashAdImage(context.Background(), "image/png", []byte("png")); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery("SELECT image_data").
		WillReturnRows(sqlmock.NewRows([]string{"image_data", "image_mime", "image_updated_at"}).
			AddRow([]byte("png"), "image/png", "2026-12-09 10:00:00"))
	raw, mime, _, err := New(db).SplashAdImage(context.Background())
	if err != nil || string(raw) != "png" || mime != "image/png" {
		t.Fatalf("raw=%q mime=%q err=%v", raw, mime, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
