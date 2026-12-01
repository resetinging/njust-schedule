package httpapi

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) adminMaterialSourceStats(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	stats, err := s.store.MaterialSourceStats(ctx)
	if err != nil {
		s.logger.Error("复习资料来源统计失败", "rid", requestIDFromHeader(w), "error", err)
		writeErrorCode(w, http.StatusInternalServerError, errorCodeDataStore, "复习资料来源统计失败", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "stats": stats})
}

func requestIDFromHeader(w http.ResponseWriter) string {
	return w.Header().Get("X-Request-ID")
}
