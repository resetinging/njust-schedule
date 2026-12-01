package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const scheduleCustomizationKeyPrefix = "schedule_customizations:"

var customCourseIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type scheduleCustomCourse struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Teacher     string            `json:"teacher"`
	Classroom   string            `json:"classroom"`
	Day         int               `json:"day"`
	Start       int               `json:"start"`
	End         int               `json:"end"`
	Weeks       string            `json:"weeks"`
	WeekType    int               `json:"week_type"`
	Note        string            `json:"note"`
	WeeklyNotes map[string]string `json:"weekly_notes"`
	CourseType  string            `json:"course_type"`
	Credits     string            `json:"credits"`
}

type scheduleCourseOverride struct {
	Name        string            `json:"name"`
	Teacher     string            `json:"teacher"`
	Classroom   string            `json:"classroom"`
	Day         int               `json:"day"`
	Start       int               `json:"start"`
	End         int               `json:"end"`
	Weeks       string            `json:"weeks"`
	WeekType    int               `json:"week_type"`
	Note        string            `json:"note"`
	WeeklyNotes map[string]string `json:"weekly_notes"`
}

type scheduleCustomizationDocument struct {
	Version       int                               `json:"version"`
	CustomCourses []scheduleCustomCourse            `json:"custom_courses"`
	Overrides     map[string]scheduleCourseOverride `json:"overrides"`
	UpdatedAt     int64                             `json:"updated_at"`
}

type saveScheduleCustomizationsRequest struct {
	BaseVersion   int                               `json:"base_version"`
	Semester      string                            `json:"semester"`
	CustomCourses []scheduleCustomCourse            `json:"custom_courses"`
	Overrides     map[string]scheduleCourseOverride `json:"overrides"`
}

func emptyScheduleCustomizationDocument() scheduleCustomizationDocument {
	return scheduleCustomizationDocument{
		CustomCourses: []scheduleCustomCourse{},
		Overrides:     map[string]scheduleCourseOverride{},
	}
}

func (s *Server) scheduleCustomizations(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	semester, ok := normalizeSemester(strings.TrimSpace(r.URL.Query().Get("semester")), false)
	if !ok {
		semester = s.semesterFor(r, sess)
	}
	document, _, err := s.loadScheduleCustomizations(r, sess.StudentID, semester)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取课表自定义设置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "semester": semester,
		"version": document.Version, "custom_courses": document.CustomCourses,
		"overrides": document.Overrides, "updated_at": document.UpdatedAt,
	})
}

func (s *Server) saveScheduleCustomizations(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body saveScheduleCustomizationsRequest
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	semester, ok := normalizeSemester(strings.TrimSpace(body.Semester), false)
	if !ok {
		writeError(w, http.StatusBadRequest, "学期格式无效")
		return
	}
	if body.BaseVersion < 0 || body.BaseVersion > 1_000_000 {
		writeError(w, http.StatusBadRequest, "课表自定义版本无效")
		return
	}
	if err := validateScheduleCustomizations(body.CustomCourses, body.Overrides); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	key := scheduleCustomizationKeyPrefix + semester
	currentRaw, err := s.store.UserSetting(r.Context(), sess.StudentID, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取课表自定义设置失败")
		return
	}
	current := emptyScheduleCustomizationDocument()
	if strings.TrimSpace(currentRaw) != "" {
		if err := json.Unmarshal([]byte(currentRaw), &current); err != nil {
			writeError(w, http.StatusConflict, "现有课表自定义数据已损坏，请联系管理员处理")
			return
		}
	}
	if current.Version != body.BaseVersion {
		writeConflictScheduleCustomizations(w, semester, current)
		return
	}

	next := scheduleCustomizationDocument{
		Version:       current.Version + 1,
		CustomCourses: body.CustomCourses,
		Overrides:     body.Overrides,
		UpdatedAt:     time.Now().Unix(),
	}
	if next.CustomCourses == nil {
		next.CustomCourses = []scheduleCustomCourse{}
	}
	if next.Overrides == nil {
		next.Overrides = map[string]scheduleCourseOverride{}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存课表自定义设置失败")
		return
	}
	if len(raw) > 60*1024 {
		writeError(w, http.StatusRequestEntityTooLarge, "课表自定义数据过大")
		return
	}
	applied, err := s.store.CompareAndSetUserSetting(r.Context(), sess.StudentID, key, currentRaw, string(raw))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			if latest, _, loadErr := s.loadScheduleCustomizations(r, sess.StudentID, semester); loadErr == nil {
				writeConflictScheduleCustomizations(w, semester, latest)
				return
			}
		}
		writeError(w, http.StatusInternalServerError, "保存课表自定义设置失败")
		return
	}
	if !applied {
		latest, _, loadErr := s.loadScheduleCustomizations(r, sess.StudentID, semester)
		if loadErr != nil {
			writeError(w, http.StatusConflict, "课表自定义设置已被其他设备修改，请刷新后重试")
			return
		}
		writeConflictScheduleCustomizations(w, semester, latest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "semester": semester,
		"version": next.Version, "custom_courses": next.CustomCourses,
		"overrides": next.Overrides, "updated_at": next.UpdatedAt,
	})
}

func (s *Server) loadScheduleCustomizations(r *http.Request, sid, semester string) (scheduleCustomizationDocument, string, error) {
	raw, err := s.store.UserSetting(r.Context(), sid, scheduleCustomizationKeyPrefix+semester)
	if err != nil {
		return scheduleCustomizationDocument{}, "", err
	}
	document := emptyScheduleCustomizationDocument()
	if strings.TrimSpace(raw) == "" {
		return document, raw, nil
	}
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		return scheduleCustomizationDocument{}, raw, err
	}
	if document.CustomCourses == nil {
		document.CustomCourses = []scheduleCustomCourse{}
	}
	if document.Overrides == nil {
		document.Overrides = map[string]scheduleCourseOverride{}
	}
	return document, raw, nil
}

func writeConflictScheduleCustomizations(w http.ResponseWriter, semester string, document scheduleCustomizationDocument) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"success": false, "message": "课表自定义设置已被其他设备修改，请刷新后重试",
		"semester": semester, "version": document.Version,
		"custom_courses": document.CustomCourses, "overrides": document.Overrides,
		"updated_at": document.UpdatedAt,
	})
}

func validateScheduleCustomizations(courses []scheduleCustomCourse, overrides map[string]scheduleCourseOverride) error {
	if len(courses) > 500 {
		return errors.New("自定义课程数量过多")
	}
	if len(overrides) > 1000 {
		return errors.New("课程覆盖数量过多")
	}
	seen := map[string]bool{}
	for index := range courses {
		course := &courses[index]
		course.ID = strings.TrimSpace(course.ID)
		if !customCourseIDPattern.MatchString(course.ID) {
			return errors.New("自定义课程编号无效")
		}
		if seen[course.ID] {
			return errors.New("自定义课程编号重复")
		}
		seen[course.ID] = true
		normalizeScheduleCustomCourse(course)
		if err := validateScheduleCourseFields(course.Name, course.Teacher, course.Classroom, course.Day, course.Start, course.End, course.WeekType, course.Weeks, course.Note, course.WeeklyNotes); err != nil {
			return err
		}
	}
	normalizedOverrides := make(map[string]scheduleCourseOverride, len(overrides))
	for rawKey, value := range overrides {
		key := strings.TrimSpace(rawKey)
		if key == "" || utf8.RuneCountInString(key) > 300 {
			return errors.New("课程覆盖键无效")
		}
		normalizeScheduleCourseOverride(&value)
		if err := validateScheduleCourseFields(value.Name, value.Teacher, value.Classroom, value.Day, value.Start, value.End, value.WeekType, value.Weeks, value.Note, value.WeeklyNotes); err != nil {
			return err
		}
		normalizedOverrides[key] = value
	}
	for key := range overrides {
		delete(overrides, key)
	}
	for key, value := range normalizedOverrides {
		overrides[key] = value
	}
	return nil
}

func normalizeScheduleCustomCourse(course *scheduleCustomCourse) {
	course.Name = strings.TrimSpace(course.Name)
	course.Teacher = strings.TrimSpace(course.Teacher)
	course.Classroom = strings.TrimSpace(course.Classroom)
	course.Weeks = strings.TrimSpace(course.Weeks)
	course.Note = strings.TrimSpace(course.Note)
	course.CourseType = strings.TrimSpace(course.CourseType)
	course.Credits = strings.TrimSpace(course.Credits)
	course.WeeklyNotes = normalizeWeeklyNotes(course.WeeklyNotes)
}

func normalizeScheduleCourseOverride(course *scheduleCourseOverride) {
	course.Name = strings.TrimSpace(course.Name)
	course.Teacher = strings.TrimSpace(course.Teacher)
	course.Classroom = strings.TrimSpace(course.Classroom)
	course.Weeks = strings.TrimSpace(course.Weeks)
	course.Note = strings.TrimSpace(course.Note)
	course.WeeklyNotes = normalizeWeeklyNotes(course.WeeklyNotes)
}

func normalizeWeeklyNotes(values map[string]string) map[string]string {
	if len(values) == 0 {
		return map[string]string{}
	}
	out := map[string]string{}
	for key, value := range values {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		week, err := strconv.Atoi(key)
		if err == nil && week > 0 && value != "" {
			out[strconv.Itoa(week)] = value
		} else if key != "" && value != "" {
			out[key] = value
		}
	}
	return out
}

func validateScheduleCourseFields(name, teacher, classroom string, day, start, end, weekType int, weeks, note string, weeklyNotes map[string]string) error {
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return errors.New("课程名称不能为空且不能超过 200 字")
	}
	if utf8.RuneCountInString(teacher) > 100 || utf8.RuneCountInString(classroom) > 100 || utf8.RuneCountInString(weeks) > 100 {
		return errors.New("教师、地点或周次信息过长")
	}
	if utf8.RuneCountInString(note) > 1000 {
		return errors.New("课程备注不能超过 1000 字")
	}
	if day < 1 || day > 7 || start < 1 || end < start || end > 14 {
		return errors.New("课程时间无效")
	}
	if weekType < 0 || weekType > 2 {
		return errors.New("课程周次类型无效")
	}
	if len(weeklyNotes) > 30 {
		return errors.New("按周备注数量过多")
	}
	for key, value := range weeklyNotes {
		week, err := strconv.Atoi(strings.TrimSpace(key))
		if err != nil || week < 1 || week > 20 {
			return errors.New("按周备注周次无效")
		}
		if utf8.RuneCountInString(value) > 500 {
			return errors.New("单周备注不能超过 500 字")
		}
	}
	return nil
}
