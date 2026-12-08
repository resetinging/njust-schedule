package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/resetinging/njust-schedule/internal/store"
)

func (s *Server) scheduleLookup(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	lookupType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	dimension := ""
	switch lookupType {
	case "room":
		lookupType, dimension = "room", "classroom"
	case "teacher":
		lookupType, dimension = "teacher", "teacher"
	default:
		writeError(w, http.StatusBadRequest, "查询类型必须是 room 或 teacher")
		return
	}
	value := strings.TrimSpace(r.URL.Query().Get("value"))
	if value == "" || !validText(value, 100) {
		writeError(w, http.StatusBadRequest, "查询内容格式无效或过长")
		return
	}
	semester := s.semesterFor(r, sess)
	if s.rateLimited("schedule-lookup:"+sess.StudentID, 60, time.Minute) {
		writeError(w, http.StatusTooManyRequests, "课表查询过于频繁，请稍后再试")
		return
	}
	if sess.IsPartner() {
		entries := partnerScheduleLookup(lookupType, value)
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true, "pending": false, "stale": false,
			"type": lookupType, "value": value, "semester": semester,
			"count": len(entries), "catalog_count": len(entries) + 1200,
			"entries": entries, "updated_at": time.Now().Unix(),
			"source": "partner_demo",
		})
		return
	}
	catalogCount, err := s.store.AuditCount(r.Context(), semester)
	if err != nil {
		s.logger.Warn("读取共享课表目录数量失败", "semester", semester, "error", err)
		writeError(w, http.StatusInternalServerError, "读取共享课表目录失败")
		return
	}
	updatedAt, err := s.auditVersion(r, semester)
	if err != nil {
		s.logger.Warn("读取共享课表目录版本失败", "semester", semester, "error", err)
		writeError(w, http.StatusInternalServerError, "读取共享课表目录版本失败")
		return
	}
	if catalogCount == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true, "pending": true, "stale": false,
			"type": lookupType, "value": value, "semester": semester,
			"count": 0, "catalog_count": 0, "entries": []store.AuditCourse{},
			"updated_at": updatedAt, "source": "audit_catalog",
			"message": "共享课表目录尚未同步，请稍后刷新",
		})
		return
	}
	entries, err := s.store.AuditScheduleLookup(r.Context(), semester, dimension, value, 2000)
	if err != nil {
		s.logger.Warn("查询共享课表失败", "semester", semester, "type", lookupType, "error", err)
		writeError(w, http.StatusInternalServerError, "查询共享课表失败")
		return
	}
	stale := updatedAt > 0 && time.Since(time.Unix(updatedAt, 0)) > 36*time.Hour
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "pending": false, "stale": stale,
		"type": lookupType, "value": value, "semester": semester,
		"count": len(entries), "catalog_count": catalogCount,
		"entries": entries, "updated_at": updatedAt,
		"source": "audit_catalog",
	})
}

func partnerScheduleLookup(lookupType, value string) []store.AuditCourse {
	teacher := "示例教师"
	room := "Ⅰ-A101"
	if lookupType == "teacher" {
		teacher = value
	} else {
		room = value
	}
	return []store.AuditCourse{
		{Name: "高等数学（Ⅰ）", ClassInfo: "示例班", Teacher: teacher, Classroom: room, Day: 1, Start: 1, End: 2, Weeks: "1-16"},
		{Name: "大学英语", ClassInfo: "示例班", Teacher: teacher, Classroom: room, Day: 3, Start: 6, End: 7, Weeks: "1-16"},
		{Name: "程序设计基础", ClassInfo: "示例班", Teacher: teacher, Classroom: room, Day: 5, Start: 8, End: 10, Weeks: "1-16"},
	}
}
