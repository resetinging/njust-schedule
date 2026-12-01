package httpapi

import (
	"net/http"

	"github.com/resetinging/njust-schedule/internal/coursecategory"
)

func (s *Server) courseCategories(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	catalog := coursecategory.Load()
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"version": catalog.Version,
		"count":   catalog.Count,
		"by_code": catalog.ByCode,
		"by_name": catalog.ByName,
	})
}
