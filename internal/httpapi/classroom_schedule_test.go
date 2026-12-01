package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/resetinging/njust-schedule/internal/jwc"
	"github.com/resetinging/njust-schedule/internal/session"
)

func TestClassroomScheduleCachedSnapshotAllowsGraduateSession(t *testing.T) {
	manager, err := session.NewManager(time.Hour, 10, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	token, err := manager.Add(t.Context(), &session.Session{
		StudentID: "126101010420", AccountType: "graduate",
	})
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{
		sessions: manager,
		cache:    map[string]cacheEntry{},
		logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	building := jwc.ClassroomBuilding{ID: "01", Name: "Ⅰ教学楼"}
	server.cacheSet(
		classroomBuildingsCacheKey("孝陵卫", "2026-2027-1"),
		classroomBuildingsResponse("孝陵卫", "2026-2027-1", []jwc.ClassroomBuilding{building}),
		24*time.Hour,
	)
	entries := []jwc.ClassroomScheduleEntry{
		{
			Room: "Ⅰ-A101", Name: "高等数学", Teacher: "张三", Weeks: "1-16周",
			Day: 1, Start: 1, End: 2,
		},
		{
			Room: "Ⅰ-A102", Name: "大学英语", Teacher: "李四", Weeks: "1-16周",
			Day: 2, Start: 3, End: 4,
		},
	}
	server.cacheSet(
		classroomScheduleRawCacheKey("孝陵卫", "2026-2027-1", building.ID, 3, 1, 13),
		entries,
		time.Hour,
	)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/classroom-schedule?semester=2026-2027-1&week=3&jc1=1&jc2=13&building=%E2%85%A0%E6%95%99%E5%AD%A6%E6%A5%BC&room=%E2%85%A0-A101",
		nil,
	)
	request.Header.Set(tokenHeader, token)

	server.classroomSchedule(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Success bool                         `json:"success"`
		Pending bool                         `json:"pending"`
		Entries []jwc.ClassroomScheduleEntry `json:"entries"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || payload.Pending || len(payload.Entries) != 1 {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}
