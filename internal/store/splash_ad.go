package store

import (
	"context"
	"database/sql"
	"errors"
)

type SplashAd struct {
	Enabled         bool
	ButtonText      string
	ButtonTarget    string
	DurationSeconds int
	ImageMIME       string
	ImageUpdatedAt  string
	UpdatedAt       string
	HasImage        bool
}

const splashAdQuery = `SELECT enabled,button_text,button_target,duration_seconds,
	COALESCE(image_mime,''),
	COALESCE(DATE_FORMAT(image_updated_at,'%Y-%m-%d %H:%i:%s'),''),
	COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),''),
	OCTET_LENGTH(COALESCE(image_data,''))>0
	FROM app_splash_ad WHERE id=1`

func (s *Store) SplashAd(ctx context.Context) (SplashAd, error) {
	var item SplashAd
	err := s.db.QueryRowContext(ctx, splashAdQuery).Scan(
		&item.Enabled, &item.ButtonText, &item.ButtonTarget, &item.DurationSeconds,
		&item.ImageMIME, &item.ImageUpdatedAt, &item.UpdatedAt, &item.HasImage,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SplashAd{
			ButtonText: "进入首页看看", ButtonTarget: "schedule", DurationSeconds: 5,
		}, nil
	}
	return item, err
}

func (s *Store) SplashAdImage(ctx context.Context) ([]byte, string, string, error) {
	var raw []byte
	var mime, updated string
	err := s.db.QueryRowContext(ctx, `SELECT image_data,COALESCE(image_mime,''),
		COALESCE(DATE_FORMAT(image_updated_at,'%Y-%m-%d %H:%i:%s'),'')
		FROM app_splash_ad
		WHERE id=1 AND image_data IS NOT NULL AND OCTET_LENGTH(image_data)>0`,
	).Scan(&raw, &mime, &updated)
	return raw, mime, updated, err
}

func (s *Store) SaveSplashAdConfig(
	ctx context.Context,
	enabled bool,
	buttonText, buttonTarget string,
	durationSeconds int,
) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO app_splash_ad
		(id,enabled,button_text,button_target,duration_seconds)
		VALUES (1,?,?,?,?)
		ON DUPLICATE KEY UPDATE
			enabled=VALUES(enabled),button_text=VALUES(button_text),
			button_target=VALUES(button_target),duration_seconds=VALUES(duration_seconds)`,
		enabled, buttonText, buttonTarget, durationSeconds,
	)
	return err
}

func (s *Store) SetSplashAdImage(ctx context.Context, mime string, raw []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO app_splash_ad
		(id,image_mime,image_data,image_updated_at)
		VALUES (1,?,?,NOW())
		ON DUPLICATE KEY UPDATE
			image_mime=VALUES(image_mime),image_data=VALUES(image_data),
			image_updated_at=NOW()`,
		mime, raw,
	)
	return err
}

func (s *Store) DeleteSplashAdImage(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE app_splash_ad
		SET image_mime='',image_data=NULL,image_updated_at=NULL WHERE id=1`)
	return err
}
