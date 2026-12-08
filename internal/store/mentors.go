package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/resetinging/njust-schedule/internal/mentor"
)

const MentorDirectorySettingKey = "mentor_directory_at"

type MentorQuery struct {
	Keyword     string
	Department  string
	MentorType  string
	Career      string
	CareerGroup string
	MentorOnly  bool
	Offset      int
	Limit       int
}

type MentorCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type MentorStats struct {
	Total       int
	MentorCount int
	Departments []MentorCount
	MentorTypes []MentorCount
	Careers     []MentorCount
}

func (s *Store) SearchMentors(ctx context.Context, query MentorQuery) ([]mentor.Record, int, error) {
	if query.Limit < 1 || query.Limit > 100 {
		query.Limit = 20
	}
	if query.Offset < 0 {
		query.Offset = 0
	}
	where := []string{"active=1"}
	args := make([]any, 0, 12)
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		where = append(where, "(name LIKE ? OR department LIKE ? OR career LIKE ? OR post LIKE ? OR mentor_type LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if department := strings.TrimSpace(query.Department); department != "" {
		where = append(where, "department=?")
		args = append(args, department)
	}
	if mentorType := strings.TrimSpace(query.MentorType); mentorType != "" {
		switch mentorType {
		case "博士生导师":
			where = append(where, "mentor_type IN (?,?)")
			args = append(args, "博士生导师", "博士生导师 / 硕士生导师")
		case "硕士生导师":
			where = append(where, "mentor_type IN (?,?)")
			args = append(args, "硕士生导师", "博士生导师 / 硕士生导师")
		default:
			where = append(where, "mentor_type=?")
			args = append(args, mentorType)
		}
	} else if query.MentorOnly {
		where = append(where, "mentor_type IN (?,?,?)")
		args = append(args, "博士生导师", "硕士生导师", "博士生导师 / 硕士生导师")
	}
	if career := strings.TrimSpace(query.Career); career != "" {
		where = append(where, "career=?")
		args = append(args, mentor.NormalizeCareer(career))
	}
	if group := strings.TrimSpace(query.CareerGroup); group != "" {
		values := mentor.CareerGroupValues(group)
		marks := strings.TrimRight(strings.Repeat("?,", len(values)), ",")
		where = append(where, "career IN ("+marks+")")
		for _, value := range values {
			args = append(args, value)
		}
	}
	condition := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM mentors WHERE "+condition, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any(nil), args...), query.Limit, query.Offset)
	rows, err := s.db.QueryContext(ctx, `SELECT teacher_key,COALESCE(site_id,''),COALESCE(column_id,''),
		COALESCE(name,''),COALESCE(department,''),COALESCE(source_department,''),
		COALESCE(career,''),COALESCE(post,''),COALESCE(mentor_type_raw,''),
		COALESCE(mentor_type,''),COALESCE(phone,''),COALESCE(email,''),
		COALESCE(postal_code,''),COALESCE(work_unit,''),COALESCE(address,''),
		COALESCE(homepage,''),COALESCE(source_url,''),COALESCE(detail_error,''),
		detail_fetched_at,active
		FROM mentors WHERE `+condition+`
		ORDER BY (mentor_type<>'') DESC,name,department,teacher_key
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	records := make([]mentor.Record, 0, min(query.Limit, total))
	for rows.Next() {
		var record mentor.Record
		var fetchedAt sql.NullTime
		if err = rows.Scan(
			&record.TeacherKey, &record.SiteID, &record.ColumnID, &record.Name,
			&record.Department, &record.SourceDepartment, &record.Career, &record.Post,
			&record.MentorTypeRaw, &record.MentorType, &record.Phone, &record.Email,
			&record.PostalCode, &record.WorkUnit, &record.Address, &record.Homepage,
			&record.SourceURL, &record.DetailError, &fetchedAt, &record.Active,
		); err != nil {
			return nil, 0, err
		}
		if fetchedAt.Valid {
			record.DetailFetchedAt = fetchedAt.Time
		}
		record.Career = mentor.NormalizeCareer(record.Career)
		records = append(records, record)
	}
	return records, total, rows.Err()
}

func (s *Store) MentorSnapshot(ctx context.Context) (map[string]mentor.Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT teacher_key,COALESCE(site_id,''),COALESCE(column_id,''),
		COALESCE(name,''),COALESCE(department,''),COALESCE(source_department,''),
		COALESCE(career,''),COALESCE(post,''),COALESCE(mentor_type_raw,''),
		COALESCE(mentor_type,''),COALESCE(phone,''),COALESCE(email,''),
		COALESCE(postal_code,''),COALESCE(work_unit,''),COALESCE(address,''),
		COALESCE(homepage,''),COALESCE(source_url,''),COALESCE(detail_error,''),
		detail_fetched_at,active
		FROM mentors`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]mentor.Record{}
	for rows.Next() {
		var record mentor.Record
		var fetchedAt sql.NullTime
		if err = rows.Scan(
			&record.TeacherKey, &record.SiteID, &record.ColumnID, &record.Name,
			&record.Department, &record.SourceDepartment, &record.Career, &record.Post,
			&record.MentorTypeRaw, &record.MentorType, &record.Phone, &record.Email,
			&record.PostalCode, &record.WorkUnit, &record.Address, &record.Homepage,
			&record.SourceURL, &record.DetailError, &fetchedAt, &record.Active,
		); err != nil {
			return nil, err
		}
		if fetchedAt.Valid {
			record.DetailFetchedAt = fetchedAt.Time
		}
		record.Career = mentor.NormalizeCareer(record.Career)
		out[record.TeacherKey] = record
	}
	return out, rows.Err()
}

func (s *Store) MentorCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM mentors WHERE active=1").Scan(&count)
	return count, err
}

func (s *Store) MentorDirectoryUpdatedAt(ctx context.Context) (int64, error) {
	raw, err := s.Setting(ctx, MentorDirectorySettingKey)
	if err != nil {
		return 0, err
	}
	value, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return value, nil
}

func (s *Store) MentorStats(ctx context.Context) (MentorStats, error) {
	stats := MentorStats{
		Departments: []MentorCount{},
		MentorTypes: []MentorCount{},
		Careers:     []MentorCount{},
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN mentor_type IN (?,?,?) THEN 1 ELSE 0 END),0)
		FROM mentors WHERE active=1`,
		"博士生导师", "硕士生导师", "博士生导师 / 硕士生导师",
	).Scan(&stats.Total, &stats.MentorCount); err != nil {
		return MentorStats{}, err
	}
	departments, err := s.mentorCounts(ctx, "department", "")
	if err != nil {
		return MentorStats{}, err
	}
	mentorTypes, err := s.mentorCounts(ctx, "mentor_type", "mentor_type<>''")
	if err != nil {
		return MentorStats{}, err
	}
	careers, err := s.mentorCounts(ctx, "career", "career<>''")
	if err != nil {
		return MentorStats{}, err
	}
	stats.Departments = departments
	stats.MentorTypes = mentorTypes
	stats.Careers = normalizeMentorCareerCounts(careers)
	return stats, nil
}

func normalizeMentorCareerCounts(values []MentorCount) []MentorCount {
	counts := map[string]int{}
	for _, item := range values {
		career := mentor.NormalizeCareer(item.Value)
		if career != "" {
			counts[career] += item.Count
		}
	}
	out := make([]MentorCount, 0, len(counts))
	for career, count := range counts {
		out = append(out, MentorCount{Value: career, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func (s *Store) mentorCounts(ctx context.Context, column, extraWhere string) ([]MentorCount, error) {
	where := "active=1 AND " + column + "<>''"
	if strings.TrimSpace(extraWhere) != "" {
		where += " AND " + extraWhere
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+column+`,COUNT(*)
		FROM mentors WHERE `+where+`
		GROUP BY `+column+`
		ORDER BY COUNT(*) DESC,`+column)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MentorCount{}
	for rows.Next() {
		var item MentorCount
		if err = rows.Scan(&item.Value, &item.Count); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ReplaceMentorSnapshot(ctx context.Context, records []mentor.Record, syncedAt time.Time) error {
	if syncedAt.IsZero() {
		syncedAt = time.Now()
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM mentors"); err != nil {
			return err
		}
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO mentors
			(teacher_key,site_id,column_id,name,department,source_department,career,post,
			 mentor_type_raw,mentor_type,phone,email,postal_code,work_unit,address,
			 homepage,source_url,detail_error,detail_fetched_at,active,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NOW())`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, record := range records {
			var fetchedAt any
			if !record.DetailFetchedAt.IsZero() {
				fetchedAt = record.DetailFetchedAt
			}
			if _, err = stmt.ExecContext(ctx,
				record.TeacherKey, record.SiteID, record.ColumnID, record.Name,
				record.Department, record.SourceDepartment, record.Career, record.Post,
				record.MentorTypeRaw, record.MentorType, record.Phone, record.Email,
				record.PostalCode, record.WorkUnit, record.Address, record.Homepage,
				record.SourceURL, record.DetailError, fetchedAt, record.Active,
			); err != nil {
				return fmt.Errorf("写入导师 %s 失败: %w", record.Name, err)
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO settings(k,v) VALUES (?,?)
			ON DUPLICATE KEY UPDATE v=VALUES(v)`,
			MentorDirectorySettingKey, strconv.FormatInt(syncedAt.Unix(), 10))
		return err
	})
}
