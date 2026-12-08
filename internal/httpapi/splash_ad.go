package httpapi

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxSplashImageBytes = 6 << 20

type splashAdPayload struct {
	Enabled         bool   `json:"enabled"`
	ButtonText      string `json:"button_text"`
	ButtonTarget    string `json:"button_target"`
	DurationSeconds int    `json:"duration_seconds"`
	ImagePath       string `json:"image_path"`
	ImageMIME       string `json:"image_mime"`
	ImageUpdatedAt  string `json:"image_updated_at"`
	UpdatedAt       string `json:"updated_at"`
	HasImage        bool   `json:"has_image"`
}

func buildSplashAdPayload(enabled bool, buttonText, buttonTarget string, duration int,
	imagePath, mime, imageUpdatedAt, updatedAt string, hasImage bool) splashAdPayload {
	return splashAdPayload{
		Enabled: enabled, ButtonText: buttonText, ButtonTarget: buttonTarget,
		DurationSeconds: duration, ImagePath: imagePath, ImageMIME: mime,
		ImageUpdatedAt: imageUpdatedAt, UpdatedAt: updatedAt, HasImage: hasImage,
	}
}

func (s *Server) splashAd(w http.ResponseWriter, r *http.Request) {
	item, err := s.store.SplashAd(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "开屏广告读取失败")
		return
	}
	path := ""
	if item.HasImage && item.ImageUpdatedAt != "" {
		path = "/api/splash/image?v=" + url.QueryEscape(item.ImageUpdatedAt)
	}
	enabled := item.Enabled && item.HasImage
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"splash": buildSplashAdPayload(
			enabled, item.ButtonText, item.ButtonTarget, item.DurationSeconds,
			path, item.ImageMIME, item.ImageUpdatedAt, item.UpdatedAt, item.HasImage,
		),
	})
}

func (s *Server) splashAdImage(w http.ResponseWriter, r *http.Request) {
	raw, mime, _, err := s.store.SplashAdImage(r.Context())
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "开屏图片读取失败")
		return
	}
	if mime == "" {
		mime = http.DetectContentType(raw)
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) adminSplashAd(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	item, err := s.store.SplashAd(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "开屏广告读取失败")
		return
	}
	path := ""
	if item.HasImage && item.ImageUpdatedAt != "" {
		path = "/api/splash/image?v=" + url.QueryEscape(item.ImageUpdatedAt)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"splash": buildSplashAdPayload(
			item.Enabled, item.ButtonText, item.ButtonTarget, item.DurationSeconds,
			path, item.ImageMIME, item.ImageUpdatedAt, item.UpdatedAt, item.HasImage,
		),
	})
}

func (s *Server) adminSaveSplashAd(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var body struct {
		Enabled         bool   `json:"enabled"`
		ButtonText      string `json:"button_text"`
		ButtonTarget    string `json:"button_target"`
		DurationSeconds int    `json:"duration_seconds"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body.ButtonText = strings.TrimSpace(body.ButtonText)
	if body.ButtonText == "" {
		body.ButtonText = "进入首页看看"
	}
	if len([]rune(body.ButtonText)) > 20 {
		writeError(w, http.StatusBadRequest, "按钮文案不能超过 20 字")
		return
	}
	switch body.ButtonTarget {
	case "", "schedule":
		body.ButtonTarget = "schedule"
	case "feature", "profile":
	default:
		writeError(w, http.StatusBadRequest, "按钮目标无效")
		return
	}
	if body.DurationSeconds < 3 || body.DurationSeconds > 10 {
		writeError(w, http.StatusBadRequest, "展示时长应为 3 到 10 秒")
		return
	}
	if err := s.store.SaveSplashAdConfig(
		r.Context(), body.Enabled, body.ButtonText, body.ButtonTarget, body.DurationSeconds,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "开屏广告保存失败")
		return
	}
	s.adminSplashAd(w, r)
}

func (s *Server) adminUploadSplashAdImage(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSplashImageBytes+1)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "开屏图片不能超过 6MB")
			return
		}
		writeError(w, http.StatusBadRequest, "读取图片失败")
		return
	}
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, "请选择开屏图片")
		return
	}
	if len(raw) > maxSplashImageBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "开屏图片不能超过 6MB")
		return
	}
	mime := http.DetectContentType(raw)
	if mime != "image/jpeg" && mime != "image/png" {
		writeError(w, http.StatusBadRequest, "开屏图片仅支持 JPG 或 PNG")
		return
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		writeError(w, http.StatusBadRequest, "图片格式无法解析")
		return
	}
	if config.Width < 320 || config.Height < 480 {
		writeError(w, http.StatusBadRequest, "图片尺寸过小，建议使用 1080×1920")
		return
	}
	if err = s.store.SetSplashAdImage(r.Context(), mime, raw); err != nil {
		writeError(w, http.StatusInternalServerError, "开屏图片保存失败")
		return
	}
	s.adminSplashAd(w, r)
}

func (s *Server) adminDeleteSplashAdImage(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if err := s.store.DeleteSplashAdImage(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "开屏图片删除失败")
		return
	}
	s.adminSplashAd(w, r)
}
