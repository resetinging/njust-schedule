package store

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

type MaterialSourceCourse struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	Department string   `json:"department"`
	Colleges   []string `json:"colleges"`
	Majors     []string `json:"majors"`
	UserCount  int      `json:"user_count"`
}

type MaterialSourceStats struct {
	Users              int                    `json:"users"`
	UsersWithProfile   int                    `json:"users_with_profile"`
	UsersWithProgramme int                    `json:"users_with_programme"`
	Courses            []MaterialSourceCourse `json:"courses"`
}

type materialSourceAccumulator struct {
	code       string
	name       string
	department string
	colleges   map[string]bool
	majors     map[string]bool
	users      map[string]bool
}

func (s *Store) MaterialSourceStats(ctx context.Context) (MaterialSourceStats, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT TRIM(student_id),k,COALESCE(v,'')
		FROM user_settings WHERE k IN ('profile','programme') ORDER BY student_id,k`)
	if err != nil {
		return MaterialSourceStats{}, err
	}
	defer rows.Close()

	type profileInfo struct {
		College string
		Major   string
	}
	profiles := map[string]profileInfo{}
	programmes := map[string][]map[string]any{}
	users := map[string]bool{}
	for rows.Next() {
		var sid, key, raw string
		if err = rows.Scan(&sid, &key, &raw); err != nil {
			return MaterialSourceStats{}, err
		}
		sid = strings.TrimSpace(sid)
		if sid == "" {
			continue
		}
		users[sid] = true
		switch key {
		case "profile":
			profiles[sid] = parseMaterialSourceProfile(raw)
		case "programme":
			programmes[sid] = parseMaterialSourceProgramme(raw)
		}
	}
	if err = rows.Err(); err != nil {
		return MaterialSourceStats{}, err
	}

	acc := map[string]*materialSourceAccumulator{}
	for sid, courses := range programmes {
		profile := profiles[sid]
		for _, course := range courses {
			name := strings.TrimSpace(stringValue(course["name"]))
			if name == "" {
				continue
			}
			code := strings.TrimSpace(stringValue(course["code"]))
			dept := strings.TrimSpace(stringValue(course["dept"]))
			key := code
			if key == "" {
				key = "name:" + normalizeMaterialSourceName(name)
			}
			entry := acc[key]
			if entry == nil {
				entry = &materialSourceAccumulator{
					code: code, name: name, department: dept,
					colleges: map[string]bool{}, majors: map[string]bool{}, users: map[string]bool{},
				}
				acc[key] = entry
			}
			entry.users[sid] = true
			if dept != "" && entry.department == "" {
				entry.department = dept
			}
			if profile.College != "" {
				entry.colleges[profile.College] = true
			}
			if profile.Major != "" {
				entry.majors[profile.Major] = true
			}
		}
	}

	courses := make([]MaterialSourceCourse, 0, len(acc))
	for _, entry := range acc {
		courses = append(courses, MaterialSourceCourse{
			Code: entry.code, Name: entry.name, Department: entry.department,
			Colleges:  sortedMaterialSourceValues(entry.colleges),
			Majors:    sortedMaterialSourceValues(entry.majors),
			UserCount: len(entry.users),
		})
	}
	sort.Slice(courses, func(i, j int) bool {
		if courses[i].Name != courses[j].Name {
			return courses[i].Name < courses[j].Name
		}
		return courses[i].Code < courses[j].Code
	})

	return MaterialSourceStats{
		Users: len(users), UsersWithProfile: len(profiles),
		UsersWithProgramme: len(programmes), Courses: courses,
	}, nil
}

func parseMaterialSourceProfile(raw string) struct {
	College string
	Major   string
} {
	var value struct {
		Base struct {
			College string `json:"college"`
			Major   string `json:"major"`
		} `json:"base"`
		Identity struct {
			Dept string `json:"dept"`
		} `json:"identity"`
	}
	_ = json.Unmarshal([]byte(raw), &value)
	college := strings.TrimSpace(value.Base.College)
	if college == "" {
		college = strings.TrimSpace(value.Identity.Dept)
	}
	return struct {
		College string
		Major   string
	}{College: college, Major: strings.TrimSpace(value.Base.Major)}
}

func parseMaterialSourceProgramme(raw string) []map[string]any {
	var value struct {
		Courses []map[string]any `json:"courses"`
	}
	_ = json.Unmarshal([]byte(raw), &value)
	return value.Courses
}

func normalizeMaterialSourceName(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.NewReplacer("（", "(", "）", ")", " ", "", "\t", "", "\n", "").Replace(value)
	return value
}

func sortedMaterialSourceValues(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}
