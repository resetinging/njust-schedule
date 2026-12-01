package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/resetinging/njust-schedule/internal/jwc"
)

func classroomBuildingsCacheKey(campus, semester string) string {
	return "classroom-buildings:" + campus + ":" + semester
}

func classroomScheduleCacheKey(campus, semester, building, room string, week, jc1, jc2 int) string {
	return fmt.Sprintf("classroom-schedule:%s:%s:%s:%s:%d:%d:%d", campus, semester, building, room, week, jc1, jc2)
}

func classroomScheduleRawCacheKey(campus, semester, building string, week, jc1, jc2 int) string {
	return fmt.Sprintf("classroom-schedule-raw:%s:%s:%s:%d:%d:%d", campus, semester, building, week, jc1, jc2)
}

func (s *Server) queryClassroomBuildings(ctx context.Context, campus, semester string) ([]jwc.ClassroomBuilding, error) {
	candidates := s.randomPersistentClients(ctx)
	defer closeSharedJWCCandidates(candidates)
	var lastErr error
	for _, candidate := range candidates {
		candidateCtx, cancel := contextWithSession(ctx, candidate.sess)
		unlock := func() {}
		if candidate.sess != nil {
			unlock = candidate.sess.Lock()
		}
		var buildings []jwc.ClassroomBuilding
		err := s.withJWC(candidateCtx, func() error {
			if err := candidate.client.Resume(candidateCtx, candidate.sid); err != nil {
				return err
			}
			var queryErr error
			buildings, queryErr = candidate.client.ClassroomBuildings(candidateCtx, campus, semester)
			return queryErr
		})
		unlock()
		cancel()
		if err == nil {
			if saveErr := s.auth.SavePersistentSession(ctx, candidate.sid, candidate.client.AccountType, candidate.client.Cookies()); saveErr != nil {
				s.logger.Warn("教室课表教学楼刷新后保存 Cookie 失败", "sid_prefix", maskedSID(candidate.sid), "error", saveErr)
			}
			return buildings, nil
		}
		lastErr = err
	}

	_, client, err := s.serviceAccountClient(ctx)
	if err == nil {
		defer client.CloseIdleConnections()
		var buildings []jwc.ClassroomBuilding
		err = s.withJWC(ctx, func() error {
			var queryErr error
			buildings, queryErr = client.ClassroomBuildings(ctx, campus, semester)
			return queryErr
		})
		if err == nil {
			return buildings, nil
		}
	}
	lastErr = err
	if lastErr == nil {
		lastErr = errors.New("没有可用的本科教务 Cookie")
	}
	return nil, lastErr
}

func (s *Server) queryClassroomSchedule(ctx context.Context, campus, semester, buildingID string, week, jc1, jc2 int) ([]jwc.ClassroomScheduleEntry, error) {
	candidates := s.randomPersistentClients(ctx)
	defer closeSharedJWCCandidates(candidates)
	var lastErr error
	for _, candidate := range candidates {
		candidateCtx, cancel := contextWithSession(ctx, candidate.sess)
		unlock := func() {}
		if candidate.sess != nil {
			unlock = candidate.sess.Lock()
		}
		var entries []jwc.ClassroomScheduleEntry
		err := s.withJWC(candidateCtx, func() error {
			if err := candidate.client.Resume(candidateCtx, candidate.sid); err != nil {
				return err
			}
			var queryErr error
			entries, queryErr = candidate.client.ClassroomSchedule(candidateCtx, campus, buildingID, semester, week, jc1, jc2)
			return queryErr
		})
		unlock()
		cancel()
		if err == nil {
			if saveErr := s.auth.SavePersistentSession(ctx, candidate.sid, candidate.client.AccountType, candidate.client.Cookies()); saveErr != nil {
				s.logger.Warn("教室课表刷新后保存 Cookie 失败", "sid_prefix", maskedSID(candidate.sid), "error", saveErr)
			}
			return entries, nil
		}
		lastErr = err
	}

	_, client, err := s.serviceAccountClient(ctx)
	if err == nil {
		defer client.CloseIdleConnections()
		var entries []jwc.ClassroomScheduleEntry
		err = s.withJWC(ctx, func() error {
			var queryErr error
			entries, queryErr = client.ClassroomSchedule(ctx, campus, buildingID, semester, week, jc1, jc2)
			return queryErr
		})
		if err == nil {
			return entries, nil
		}
	}
	lastErr = err
	if lastErr == nil {
		lastErr = errors.New("没有可用的本科教务 Cookie")
	}
	return nil, lastErr
}

func partnerClassroomBuildings() []jwc.ClassroomBuilding {
	return []jwc.ClassroomBuilding{
		{ID: "demo-1", Name: "Ⅰ教学楼"},
		{ID: "demo-2", Name: "Ⅱ教学楼"},
	}
}

func partnerClassroomSchedule(room string, week int) []jwc.ClassroomScheduleEntry {
	if room == "" {
		room = "Ⅰ-A101"
	}
	return []jwc.ClassroomScheduleEntry{
		{Room: room, Name: "高等数学（Ⅰ）", Teacher: "示例教师", Weeks: "1-16周", Classes: []string{"示例班"}, Day: 1, Start: 1, End: 2},
		{Room: room, Name: "大学英语", Teacher: "示例教师", Weeks: "1-16周", Classes: []string{"示例班"}, Day: 3, Start: 6, End: 7},
		{Room: room, Name: "程序设计基础", Teacher: "示例教师", Weeks: fmt.Sprintf("%d周", max(1, week)), Classes: []string{"示例班"}, Day: 5, Start: 8, End: 10},
	}
}

func filterClassroomEntries(values []jwc.ClassroomScheduleEntry, room string) []jwc.ClassroomScheduleEntry {
	room = strings.TrimSpace(room)
	if room == "" {
		return values
	}
	out := make([]jwc.ClassroomScheduleEntry, 0, len(values))
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value.Room), room) || strings.Contains(value.Room, room) || strings.Contains(room, value.Room) {
			if strings.TrimSpace(value.Room) == "" {
				value.Room = room
			}
			out = append(out, value)
		}
	}
	if len(out) == 0 {
		for _, value := range values {
			if strings.TrimSpace(value.Room) == "" {
				value.Room = room
				out = append(out, value)
			}
		}
	}
	return out
}

func classroomBuildingsResponse(campus, semester string, values []jwc.ClassroomBuilding) map[string]any {
	return map[string]any{
		"success": true, "campus": campus, "semester": semester,
		"count": len(values), "buildings": values, "updated_at": time.Now().Unix(),
	}
}

func classroomScheduleResponse(campus, semester string, week, jc1, jc2 int, building jwc.ClassroomBuilding, room string, values []jwc.ClassroomScheduleEntry) map[string]any {
	sort.SliceStable(values, func(i, j int) bool {
		if values[i].Room != values[j].Room {
			return values[i].Room < values[j].Room
		}
		if values[i].Day != values[j].Day {
			return values[i].Day < values[j].Day
		}
		if values[i].Start != values[j].Start {
			return values[i].Start < values[j].Start
		}
		return values[i].Name < values[j].Name
	})
	return map[string]any{
		"success": true, "pending": false, "campus": campus, "semester": semester,
		"week": week, "jc1": jc1, "jc2": jc2,
		"building": building, "building_id": building.ID, "building_name": building.Name,
		"room": room, "count": len(values), "entries": values,
		"updated_at": time.Now().Unix(),
	}
}

func classroomSchedulePending(campus, semester string, week, jc1, jc2 int, building jwc.ClassroomBuilding, room string) map[string]any {
	return map[string]any{
		"success": true, "pending": true, "campus": campus, "semester": semester,
		"week": week, "jc1": jc1, "jc2": jc2,
		"building": building, "building_id": building.ID, "building_name": building.Name,
		"room": room, "count": 0, "entries": []jwc.ClassroomScheduleEntry{},
		"message": "服务端正在准备教室课表，请稍后刷新",
	}
}

func (s *Server) classroomBuildings(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	campus := normalizedCampus(r.URL.Query().Get("campus"))
	semester := s.semesterFor(r, sess)
	if sess.IsPartner() {
		writeJSON(w, http.StatusOK, classroomBuildingsResponse(campus, semester, partnerClassroomBuildings()))
		return
	}
	key := classroomBuildingsCacheKey(campus, semester)
	if value, ok := s.cacheGet(key); ok {
		if payload, valid := value.(map[string]any); valid {
			writeJSON(w, http.StatusOK, payload)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), max(15*time.Second, s.cfg.JWCRequestTimeout))
	defer cancel()
	values, err := s.queryClassroomBuildings(ctx, campus, semester)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "教学楼列表暂时不可用，请稍后重试")
		return
	}
	payload := classroomBuildingsResponse(campus, semester, values)
	s.cacheSet(key, payload, 24*time.Hour)
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) classroomSchedule(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	campus := normalizedCampus(q.Get("campus"))
	semester := s.semesterFor(r, sess)
	week := parseInt(q.Get("week"), 0, 0, 30)
	if week == 0 {
		firstMonday, err := s.store.UserSetting(r.Context(), sess.StudentID, "first_week_date:"+semester)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取教学周次失败")
			return
		}
		if firstMonday == "" {
			firstMonday, _ = s.store.Setting(r.Context(), "first_week_date")
		}
		week = teachingWeek(firstMonday, time.Now())
	}
	jc1 := parseInt(q.Get("jc1"), 1, 1, 13)
	jc2 := parseInt(q.Get("jc2"), 13, jc1, 13)
	buildingName := strings.TrimSpace(q.Get("building"))
	buildingID := strings.TrimSpace(q.Get("building_id"))
	room := strings.TrimSpace(q.Get("room"))
	if len([]rune(room)) > 100 || len([]rune(buildingName)) > 100 || len([]rune(buildingID)) > 100 {
		writeError(w, http.StatusBadRequest, "教学楼或教室参数无效")
		return
	}
	if buildingID == "" && buildingName == "" && room == "" {
		writeError(w, http.StatusBadRequest, "请选择教学楼或教室")
		return
	}

	if sess.IsPartner() {
		building := jwc.ClassroomBuilding{ID: "demo-1", Name: buildingName}
		if building.Name == "" {
			building.Name = "Ⅰ教学楼"
		}
		entries := filterClassroomEntries(partnerClassroomSchedule(room, week), room)
		writeJSON(w, http.StatusOK, classroomScheduleResponse(campus, semester, week, jc1, jc2, building, room, entries))
		return
	}

	building, err := s.resolveClassroomBuilding(r.Context(), campus, semester, buildingID, buildingName, room)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	key := classroomScheduleCacheKey(campus, semester, building.ID, room, week, jc1, jc2)
	if value, ok := s.cacheGet(key); ok {
		if payload, valid := value.(map[string]any); valid {
			writeJSON(w, http.StatusOK, payload)
			return
		}
	}
	if value, ok := s.cacheGet(classroomScheduleRawCacheKey(campus, semester, building.ID, week, jc1, jc2)); ok {
		if entries, valid := value.([]jwc.ClassroomScheduleEntry); valid {
			entries = filterClassroomEntries(entries, room)
			payload := classroomScheduleResponse(campus, semester, week, jc1, jc2, building, room, entries)
			s.cacheSet(key, payload, untilTomorrow())
			writeJSON(w, http.StatusOK, payload)
			return
		}
	}
	s.scheduleClassroomCacheRefresh(campus, semester, building, room, week, jc1, jc2)
	writeJSON(w, http.StatusOK, classroomSchedulePending(campus, semester, week, jc1, jc2, building, room))
}

func normalizedCampus(value string) string {
	if strings.TrimSpace(value) == "江阴" {
		return "江阴"
	}
	return "孝陵卫"
}

func (s *Server) resolveClassroomBuilding(ctx context.Context, campus, semester, buildingID, buildingName, room string) (jwc.ClassroomBuilding, error) {
	key := classroomBuildingsCacheKey(campus, semester)
	var buildings []jwc.ClassroomBuilding
	if value, ok := s.cacheGet(key); ok {
		if payload, valid := value.(map[string]any); valid {
			buildings, _ = payload["buildings"].([]jwc.ClassroomBuilding)
		}
	}
	if len(buildings) == 0 {
		values, err := s.queryClassroomBuildings(ctx, campus, semester)
		if err != nil {
			return jwc.ClassroomBuilding{}, errors.New("教学楼列表暂时不可用，请稍后重试")
		}
		buildings = values
		s.cacheSet(key, classroomBuildingsResponse(campus, semester, values), 24*time.Hour)
	}
	for _, building := range buildings {
		if buildingID != "" && building.ID == buildingID {
			return building, nil
		}
		if buildingName != "" && building.Name == buildingName {
			return building, nil
		}
	}
	if buildingName == "" && room != "" {
		for _, building := range buildings {
			if strings.Contains(room, building.Name) || strings.Contains(building.Name, roomBuildingPrefix(room)) {
				return building, nil
			}
		}
	}
	return jwc.ClassroomBuilding{}, errors.New("未找到对应教学楼")
}

func roomBuildingPrefix(room string) string {
	for index, char := range room {
		if index > 0 && (char == '-' || char == '－' || (char >= '0' && char <= '9')) {
			return room[:index]
		}
	}
	return room
}

func (s *Server) scheduleClassroomCacheRefresh(campus, semester string, building jwc.ClassroomBuilding, room string, week, jc1, jc2 int) {
	if s.ctx == nil {
		return
	}
	rawKey := classroomScheduleRawCacheKey(campus, semester, building.ID, week, jc1, jc2)
	responseKey := classroomScheduleCacheKey(campus, semester, building.ID, room, week, jc1, jc2)
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, max(2*time.Minute, 3*s.cfg.JWCRequestTimeout))
		defer cancel()
		_, err := doOnceValue(ctx, s, "classroom-refresh:"+rawKey, func(callCtx context.Context) (int, error) {
			entries, queryErr := s.queryClassroomSchedule(callCtx, campus, semester, building.ID, week, jc1, jc2)
			if queryErr != nil {
				return 0, queryErr
			}
			s.cacheSet(rawKey, entries, untilTomorrow())
			filtered := filterClassroomEntries(entries, room)
			s.cacheSet(responseKey, classroomScheduleResponse(campus, semester, week, jc1, jc2, building, room, filtered), untilTomorrow())
			return len(entries), nil
		})
		if err != nil {
			s.logger.Warn("教室课表后台准备失败", "campus", campus, "building", building.Name, "week", week, "error", err)
			return
		}
		if value, ok := s.cacheGet(rawKey); ok {
			if entries, valid := value.([]jwc.ClassroomScheduleEntry); valid {
				filtered := filterClassroomEntries(entries, room)
				s.cacheSet(responseKey, classroomScheduleResponse(campus, semester, week, jc1, jc2, building, room, filtered), untilTomorrow())
			}
		}
	}()
}
