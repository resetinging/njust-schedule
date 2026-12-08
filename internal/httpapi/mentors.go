package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/resetinging/njust-schedule/internal/mentor"
	"github.com/resetinging/njust-schedule/internal/store"
)

const (
	mentorDetailFreshFor = 30 * 24 * time.Hour
	mentorStaleAfter     = 36 * time.Hour
	mentorDetailWorkers  = 4
	mentorDetailDelay    = 120 * time.Millisecond
)

type mentorSource interface {
	FetchCatalog(context.Context) (mentor.Catalog, error)
	FetchDetail(context.Context, string) (mentor.Detail, error)
}

type mentorSyncState struct {
	Running       bool   `json:"running"`
	Force         bool   `json:"force"`
	StartedAt     int64  `json:"last_started_at"`
	FinishedAt    int64  `json:"last_finished_at"`
	Success       *bool  `json:"last_success"`
	Count         int    `json:"last_count"`
	FailedDetails int    `json:"last_failed_details"`
	Error         string `json:"last_error"`
	Warning       string `json:"last_warning"`
}

func (s *Server) mentorsMeta(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	stats, err := s.store.MentorStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导师目录统计读取失败")
		return
	}
	updatedAt, err := s.store.MentorDirectoryUpdatedAt(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导师目录版本读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"total":   stats.Total, "mentor_count": stats.MentorCount,
		"departments": stats.Departments, "mentor_types": stats.MentorTypes,
		"careers": stats.Careers, "career_groups": mentorCareerGroups(stats.Careers),
		"updated_at": updatedAt, "stale": mentorDataStale(updatedAt),
	})
}

func (s *Server) mentorsSearch(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	query := r.URL.Query()
	keyword := strings.TrimSpace(query.Get("keyword"))
	if !validText(keyword, 100) {
		writeError(w, http.StatusBadRequest, "导师关键词格式无效或过长")
		return
	}
	department := strings.TrimSpace(query.Get("department"))
	mentorType := strings.TrimSpace(query.Get("mentor_type"))
	career := strings.TrimSpace(query.Get("career"))
	careerGroup := strings.TrimSpace(query.Get("career_group"))
	if !validText(department, 200) || !validText(mentorType, 100) || !validText(career, 100) {
		writeError(w, http.StatusBadRequest, "导师筛选条件格式无效")
		return
	}
	if careerGroup != "" && !mentor.ValidCareerGroup(careerGroup) {
		writeError(w, http.StatusBadRequest, "职称分组无效")
		return
	}
	page := parseInt(query.Get("page"), 1, 1, 10000)
	pageSize := parseInt(query.Get("page_size"), 20, 1, 100)
	mentorOnly := true
	if raw := strings.ToLower(strings.TrimSpace(query.Get("mentor_only"))); raw == "0" || raw == "false" || raw == "off" {
		mentorOnly = false
	}
	if s.rateLimited("mentors:"+s.clientIP(r), 120, time.Minute) {
		writeError(w, http.StatusTooManyRequests, "导师查询过于频繁，请稍后再试")
		return
	}
	records, total, err := s.store.SearchMentors(r.Context(), store.MentorQuery{
		Keyword: keyword, Department: department, MentorType: mentorType,
		Career: career, CareerGroup: careerGroup, MentorOnly: mentorOnly,
		Offset: (page - 1) * pageSize, Limit: pageSize,
	})
	if err != nil {
		s.logger.Warn("导师目录查询失败", "error", err)
		writeError(w, http.StatusInternalServerError, "导师目录读取失败")
		return
	}
	updatedAt, err := s.store.MentorDirectoryUpdatedAt(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导师目录版本读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "teachers": records, "page": page, "page_size": pageSize,
		"total": total, "has_more": page*pageSize < total,
		"mentor_only": mentorOnly, "updated_at": updatedAt,
		"stale": mentorDataStale(updatedAt),
	})
}

func (s *Server) adminMentorsStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	status, err := s.mentorDirectoryStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导师目录状态读取失败")
		return
	}
	status["success"] = true
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) adminMentorsSync(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	force := false
	var body struct {
		Force bool `json:"force"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	force = body.Force
	started := s.startMentorSync(force)
	status, err := s.mentorDirectoryStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导师目录状态读取失败")
		return
	}
	message := "已有导师目录同步任务正在运行"
	if started {
		if force {
			message = "已开始强制全量同步，完成后会替换导师目录"
		} else {
			message = "已开始增量同步，完成后会替换导师目录"
		}
	}
	code := http.StatusOK
	if started {
		code = http.StatusAccepted
	}
	writeJSON(w, code, map[string]any{
		"success": true, "started": started, "force": force,
		"message": message, "status": status,
	})
}

func (s *Server) mentorDirectoryStatus(ctx context.Context) (map[string]any, error) {
	stats, err := s.store.MentorStats(ctx)
	if err != nil {
		return nil, err
	}
	updatedAt, err := s.store.MentorDirectoryUpdatedAt(ctx)
	if err != nil {
		return nil, err
	}
	s.mentorMu.Lock()
	state := s.mentorSync
	s.mentorMu.Unlock()
	return map[string]any{
		"total": stats.Total, "mentor_count": stats.MentorCount,
		"departments": len(stats.Departments), "updated_at": updatedAt,
		"empty": stats.Total == 0, "stale": mentorDataStale(updatedAt),
		"running": state.Running, "force": state.Force,
		"last_started_at": state.StartedAt, "last_finished_at": state.FinishedAt,
		"last_success": state.Success, "last_count": state.Count,
		"last_failed_details": state.FailedDetails,
		"last_error":          state.Error, "last_warning": state.Warning,
	}, nil
}

func mentorDataStale(updatedAt int64) bool {
	return updatedAt <= 0 || time.Since(time.Unix(updatedAt, 0)) > mentorStaleAfter
}

func (s *Server) startMentorSync(force bool) bool {
	s.mentorMu.Lock()
	if s.mentorSync.Running {
		s.mentorMu.Unlock()
		return false
	}
	s.mentorSync = mentorSyncState{Running: true, Force: force, StartedAt: time.Now().Unix()}
	s.mentorMu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(s.ctx, 2*time.Hour)
		defer cancel()
		count, failed, err := s.syncMentorDirectory(ctx, force)
		success := err == nil
		warning := ""
		if err != nil {
			s.logger.Warn("导师目录同步失败", "force", force, "error", err)
		} else if failed > 0 {
			warning = fmt.Sprintf("%d 位教师详情暂时读取失败，已保留可用的目录信息，后续同步会重试", failed)
			s.logger.Warn("导师目录部分详情读取失败", "failed", failed)
		} else {
			s.logger.Info("导师目录同步完成", "count", count, "force", force)
		}
		s.mentorMu.Lock()
		s.mentorSync.Running = false
		s.mentorSync.FinishedAt = time.Now().Unix()
		s.mentorSync.Success = &success
		s.mentorSync.Count = count
		s.mentorSync.FailedDetails = failed
		s.mentorSync.Error = errorText(err)
		s.mentorSync.Warning = warning
		s.mentorMu.Unlock()
	}()
	return true
}

func (s *Server) syncMentorDirectory(ctx context.Context, force bool) (int, int, error) {
	if err := s.ensureMentorBaseline(ctx); err != nil {
		return 0, 0, err
	}
	if s.mentorSource == nil {
		return 0, 0, errors.New("导师目录上游客户端未初始化")
	}
	existing, err := s.store.MentorSnapshot(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("读取现有导师快照失败: %w", err)
	}
	catalog, err := s.mentorSource.FetchCatalog(ctx)
	if err != nil {
		return 0, 0, err
	}
	now := time.Now()
	records := make([]mentor.Record, len(catalog.Teachers))
	var fetchIndexes []int
	for i, entry := range catalog.Teachers {
		record := mentor.Record{
			TeacherKey: entry.Key, SiteID: entry.SiteID, ColumnID: entry.ColumnID,
			Name: entry.Name, Department: entry.Department,
			SourceDepartment: entry.SourceDepartment, Career: entry.Career, Post: entry.Post,
			Homepage: entry.Homepage, SourceURL: entry.SourceURL, Active: true,
		}
		old, hasOld := existing[entry.Key]
		if entry.Homepage == "" {
			if hasOld {
				copyMentorDetail(&record, old)
			}
			records[i] = record
			continue
		}
		if hasOld && !force && old.DetailError == "" &&
			!old.DetailFetchedAt.IsZero() &&
			now.Sub(old.DetailFetchedAt) < mentorDetailFreshFor &&
			old.Homepage == entry.Homepage {
			copyMentorDetail(&record, old)
			records[i] = record
			continue
		}
		records[i] = record
		fetchIndexes = append(fetchIndexes, i)
	}
	failures := s.fetchMentorDetails(ctx, catalog.Teachers, records, fetchIndexes, existing)
	if err = ctx.Err(); err != nil {
		return 0, failures, err
	}
	if err = s.store.ReplaceMentorSnapshot(ctx, records, now); err != nil {
		return 0, failures, fmt.Errorf("保存导师快照失败: %w", err)
	}
	return len(records), failures, nil
}

func (s *Server) fetchMentorDetails(
	ctx context.Context,
	entries []mentor.CatalogEntry,
	records []mentor.Record,
	indexes []int,
	existing map[string]mentor.Record,
) int {
	if len(indexes) == 0 {
		return 0
	}
	jobs := make(chan int)
	results := make(chan struct {
		index  int
		detail mentor.Detail
		err    error
	}, len(indexes))
	var wg sync.WaitGroup
	worker := func() {
		defer wg.Done()
		for index := range jobs {
			if ctx.Err() != nil {
				return
			}
			detail, err := s.mentorSource.FetchDetail(ctx, entries[index].Homepage)
			results <- struct {
				index  int
				detail mentor.Detail
				err    error
			}{index: index, detail: detail, err: err}
			if mentorDetailDelay > 0 {
				timer := time.NewTimer(mentorDetailDelay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}
	}
	for i := 0; i < mentorDetailWorkers; i++ {
		wg.Add(1)
		go worker()
	}
	go func() {
		defer close(jobs)
		for _, index := range indexes {
			select {
			case jobs <- index:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()
	failures := 0
	for result := range results {
		old, hasOld := existing[entries[result.index].Key]
		if result.err != nil {
			failures++
			if hasOld {
				copyMentorDetail(&records[result.index], old)
			}
			records[result.index].DetailError = result.err.Error()
			continue
		}
		applyMentorDetail(&records[result.index], result.detail)
		records[result.index].DetailFetchedAt = time.Now()
		records[result.index].DetailError = ""
	}
	return failures
}

func (s *Server) ensureMentorBaseline(ctx context.Context) error {
	count, err := s.store.MentorCount(ctx)
	if err != nil {
		return fmt.Errorf("检查导师目录基线失败: %w", err)
	}
	if count > 0 {
		return nil
	}
	records, err := mentor.LoadBaseline()
	if err != nil {
		return fmt.Errorf("读取导师目录基线失败: %w", err)
	}
	if err = s.store.ReplaceMentorSnapshot(ctx, records, time.Now()); err != nil {
		return fmt.Errorf("写入导师目录基线失败: %w", err)
	}
	s.logger.Info("导师目录基线已导入", "count", len(records))
	return nil
}

func copyMentorDetail(record *mentor.Record, source mentor.Record) {
	record.Name = firstNonEmptyString(record.Name, source.Name)
	record.Department = firstNonEmptyString(record.Department, source.Department)
	record.Career = firstNonEmptyString(record.Career, source.Career)
	record.Post = firstNonEmptyString(record.Post, source.Post)
	record.MentorTypeRaw = source.MentorTypeRaw
	record.MentorType = source.MentorType
	record.Phone = source.Phone
	record.Email = source.Email
	record.PostalCode = source.PostalCode
	record.WorkUnit = source.WorkUnit
	record.Address = source.Address
	record.DetailFetchedAt = source.DetailFetchedAt
	record.DetailError = source.DetailError
}

func applyMentorDetail(record *mentor.Record, detail mentor.Detail) {
	record.Name = firstNonEmptyString(detail.DetailName, record.Name)
	record.Career = firstNonEmptyString(mentor.NormalizeCareer(detail.DetailCareer), record.Career)
	record.Department = firstNonEmptyString(record.Department, detail.CurrentDepartment)
	record.MentorTypeRaw = mentor.NormalizeContact(detail.MentorTypeRaw)
	record.MentorType = mentor.NormalizeMentorType(detail.MentorTypeRaw)
	record.Phone = mentor.NormalizeContact(detail.Phone)
	record.Email = mentor.NormalizeContact(detail.Email)
	record.PostalCode = mentor.NormalizeContact(detail.PostalCode)
	record.WorkUnit = mentor.NormalizeContact(detail.WorkUnit)
	record.Address = mentor.NormalizeContact(detail.Address)
}

func mentorCareerGroups(careers []store.MentorCount) []store.MentorCount {
	counts := map[string]int{}
	for _, item := range careers {
		group := mentor.CareerGroup(item.Value)
		if group != "" {
			counts[group] += item.Count
		}
	}
	out := make([]store.MentorCount, 0, len(counts))
	for _, group := range mentor.CareerGroupOrder() {
		if counts[group] > 0 {
			out = append(out, store.MentorCount{Value: group, Count: counts[group]})
		}
	}
	return out
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
