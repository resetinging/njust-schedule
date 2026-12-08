package mentor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL       = "https://teacher.njust.edu.cn"
	defaultQueryURL      = defaultBaseURL + "/_wp3services/generalQuery?queryObj=teacherHome"
	directoryPageSize    = 5000
	departmentPageSize   = 1000
	enrichConcurrency    = 3
	requestRetryAttempts = 3
)

type Client struct {
	BaseURL  string
	QueryURL string
	HTTP     *http.Client
}

type queryResponse struct {
	Total     int              `json:"total"`
	PageCount int              `json:"pageCount"`
	Data      []map[string]any `json:"data"`
}

func NewClient() *Client {
	return &Client{
		BaseURL:  defaultBaseURL,
		QueryURL: defaultQueryURL,
		HTTP: &http.Client{
			Timeout: 25 * time.Second,
		},
	}
}

func (c *Client) FetchCatalog(ctx context.Context) (Catalog, error) {
	if c == nil {
		return Catalog{}, fmt.Errorf("导师目录客户端未初始化")
	}
	departments, err := c.fetchDepartments(ctx)
	if err != nil {
		return Catalog{}, fmt.Errorf("读取学院目录失败: %w", err)
	}
	raw, err := c.fetchAllDirectoryRows(ctx)
	if err != nil {
		return Catalog{}, fmt.Errorf("读取教师目录失败: %w", err)
	}
	byKey := make(map[string]CatalogEntry, len(raw))
	for _, row := range raw {
		entry := catalogEntryFromRow(row)
		if entry.Key == "" {
			continue
		}
		mergeCatalogEntry(byKey, entry)
	}
	if err = c.enrichDirectory(ctx, departments, byKey); err != nil {
		return Catalog{}, err
	}
	teachers := make([]CatalogEntry, 0, len(byKey))
	for _, entry := range byKey {
		entry.Department = NormalizeDepartment(entry.Department)
		entry.SourceDepartment = strings.TrimSpace(entry.SourceDepartment)
		entry.Name = CleanText(entry.Name)
		entry.Career = NormalizeCareer(entry.Career)
		entry.Post = CleanText(entry.Post)
		entry.Homepage = NormalizeHomepage(entry.Homepage)
		entry.SourceURL = strings.TrimSpace(entry.SourceURL)
		if entry.Name == "" {
			continue
		}
		teachers = append(teachers, entry)
	}
	sort.Slice(teachers, func(i, j int) bool {
		if teachers[i].Name != teachers[j].Name {
			return teachers[i].Name < teachers[j].Name
		}
		return teachers[i].Key < teachers[j].Key
	})
	if len(teachers) == 0 {
		return Catalog{}, fmt.Errorf("教师目录为空")
	}
	return Catalog{Departments: departments, Teachers: teachers}, nil
}

func (c *Client) FetchDetail(ctx context.Context, homepage string) (Detail, error) {
	homepage = NormalizeHomepage(homepage)
	if homepage == "" {
		return Detail{}, fmt.Errorf("个人主页链接为空")
	}
	var lastErr error
	urls := []string{homepage}
	if strings.HasPrefix(homepage, "https://") {
		urls = append(urls, strings.Replace(homepage, "https://", "http://", 1))
	}
	for _, target := range urls {
		for attempt := 1; attempt <= requestRetryAttempts; attempt++ {
			if err := ctx.Err(); err != nil {
				return Detail{}, err
			}
			body, err := c.fetchBytes(ctx, target, http.MethodGet, "", nil)
			if err == nil {
				detail, parseErr := ParseDetailHTML(string(body))
				if parseErr == nil {
					return detail, nil
				}
				lastErr = parseErr
			} else {
				lastErr = err
			}
			if attempt < requestRetryAttempts {
				if err := sleepContext(ctx, time.Duration(400*attempt)*time.Millisecond); err != nil {
					return Detail{}, err
				}
			}
		}
	}
	return Detail{}, lastErr
}

func (c *Client) fetchDepartments(ctx context.Context) ([]Department, error) {
	form := url.Values{}
	form.Set("pageIndex", "1")
	form.Set("rows", "100")
	form.Set("articleType", "0")
	form.Set("departmentSearch", "1")
	form.Set("returnInfos", mustJSON([]map[string]string{
		{"field": "collegeId", "name": "collegeId"},
		{"field": "fullDepartName", "name": "fullDepartName"},
	}))
	var payload queryResponse
	if err := c.postQuery(ctx, form, &payload); err != nil {
		return nil, err
	}
	departments := make([]Department, 0, len(payload.Data))
	for _, row := range payload.Data {
		id := valueString(row["collegeId"])
		name := CleanText(valueString(row["fullDepartName"]))
		if id == "" || name == "" {
			continue
		}
		departments = append(departments, Department{ID: id, Name: name})
	}
	if len(departments) == 0 {
		return nil, fmt.Errorf("学院目录为空")
	}
	return departments, nil
}

func (c *Client) fetchAllDirectoryRows(ctx context.Context) ([]map[string]any, error) {
	first, err := c.fetchDirectoryPage(ctx, 1, directoryPageSize, "")
	if err != nil {
		return nil, err
	}
	pageCount := first.PageCount
	if pageCount < 1 {
		pageCount = 1
	}
	if first.Total > directoryPageSize {
		pageCount = max(pageCount, (first.Total+directoryPageSize-1)/directoryPageSize)
	}
	rows := append([]map[string]any(nil), first.Data...)
	for page := 2; page <= pageCount; page++ {
		payload, fetchErr := c.fetchDirectoryPage(ctx, page, directoryPageSize, "")
		if fetchErr != nil {
			return nil, fetchErr
		}
		rows = append(rows, payload.Data...)
	}
	return rows, nil
}

func (c *Client) enrichDirectory(ctx context.Context, departments []Department, byKey map[string]CatalogEntry) error {
	if len(departments) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan Department)
	errCh := make(chan error, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < enrichConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for department := range jobs {
				if ctx.Err() != nil {
					return
				}
				payload, err := c.fetchDirectoryPage(ctx, 1, departmentPageSize, department.ID)
				if err != nil {
					select {
					case errCh <- fmt.Errorf("读取单位 %s 教师属性失败: %w", department.Name, err):
						cancel()
					default:
					}
					return
				}
				mu.Lock()
				for _, row := range payload.Data {
					entry := catalogEntryFromRow(row)
					if entry.Key != "" {
						mergeCatalogEntry(byKey, entry)
					}
				}
				mu.Unlock()
				if err := sleepContext(ctx, 100*time.Millisecond); err != nil {
					return
				}
			}
		}()
	}
	for _, department := range departments {
		select {
		case jobs <- department:
		case <-ctx.Done():
			break
		}
	}
	close(jobs)
	wg.Wait()
	select {
	case err := <-errCh:
		return err
	default:
		return ctx.Err()
	}
}

func (c *Client) fetchDirectoryPage(ctx context.Context, page, rows int, departmentID string) (queryResponse, error) {
	form := url.Values{}
	form.Set("siteId", "3")
	form.Set("pageIndex", strconv.Itoa(page))
	form.Set("rows", strconv.Itoa(rows))
	form.Set("conditions", mustJSON([]map[string]string{
		{"field": "language", "value": "1", "judge": "="},
		{"field": "title", "value": "", "judge": "like"},
		{"field": "ownDepartment", "value": departmentID, "judge": "="},
		{"field": "published", "value": "1", "judge": "="},
	}))
	form.Set("orders", mustJSON([]map[string]string{{"field": "letter", "type": "asc"}}))
	form.Set("returnInfos", mustJSON([]map[string]string{
		{"field": "title", "name": "title"},
		{"field": "career", "name": "career"},
		{"field": "post", "name": "post"},
		{"field": "department", "name": "department"},
		{"field": "cnUrl", "name": "cnUrl"},
	}))
	form.Set("articleType", "1")
	form.Set("level", "0")
	var payload queryResponse
	if err := c.postQuery(ctx, form, &payload); err != nil {
		return queryResponse{}, err
	}
	if payload.Data == nil {
		payload.Data = []map[string]any{}
	}
	return payload, nil
}

func (c *Client) postQuery(ctx context.Context, form url.Values, out any) error {
	target := strings.TrimSpace(c.QueryURL)
	if target == "" {
		target = defaultQueryURL
	}
	targets := []string{target}
	if strings.HasPrefix(target, "https://") {
		targets = append(targets, strings.Replace(target, "https://", "http://", 1))
	}
	payload := form.Encode()
	var body []byte
	var err error
	for _, endpoint := range targets {
		for attempt := 1; attempt <= requestRetryAttempts; attempt++ {
			body, err = c.fetchBytes(ctx, endpoint, http.MethodPost,
				"application/x-www-form-urlencoded; charset=UTF-8", strings.NewReader(payload))
			if err == nil {
				break
			}
			if attempt < requestRetryAttempts {
				if err = sleepContext(ctx, time.Duration(350*attempt)*time.Millisecond); err != nil {
					return err
				}
			}
		}
		if err == nil {
			break
		}
	}
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	if err = decoder.Decode(out); err != nil {
		return fmt.Errorf("解析目录响应失败: %w", err)
	}
	return nil
}

func (c *Client) fetchBytes(ctx context.Context, target, method, contentType string, body io.Reader) ([]byte, error) {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; NJUST-Teacher-Directory/1.0)")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.6")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const maxResponseBytes = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("响应内容过大")
	}
	return data, nil
}

func catalogEntryFromRow(row map[string]any) CatalogEntry {
	siteID := valueString(row["siteId"])
	columnID := valueString(row["columnId"])
	homepage := NormalizeHomepage(valueString(row["cnUrl"]))
	name := CleanText(valueString(row["title"]))
	key := siteID + ":" + columnID
	if siteID == "" || columnID == "" {
		if homepage != "" {
			sum := sha256.Sum256([]byte(homepage))
			key = "url:" + hex.EncodeToString(sum[:8])
		} else {
			sum := sha256.Sum256([]byte(name + "|" + CleanText(valueString(row["department"]))))
			key = "name:" + hex.EncodeToString(sum[:8])
		}
	}
	rawDepartment := CleanText(valueString(row["department"]))
	return CatalogEntry{
		Key: key, SiteID: siteID, ColumnID: columnID,
		Name: name, Department: rawDepartment, SourceDepartment: rawDepartment,
		Career:    CleanText(valueString(row["career"])),
		Post:      CleanText(valueString(row["post"])),
		Homepage:  homepage,
		SourceURL: strings.TrimSpace(valueString(row["cnUrl"])),
	}
}

func mergeCatalogEntry(byKey map[string]CatalogEntry, incoming CatalogEntry) {
	existing, ok := byKey[incoming.Key]
	if !ok {
		byKey[incoming.Key] = incoming
		return
	}
	existing.SiteID = firstNonEmpty(incoming.SiteID, existing.SiteID)
	existing.ColumnID = firstNonEmpty(incoming.ColumnID, existing.ColumnID)
	existing.Name = firstNonEmpty(incoming.Name, existing.Name)
	existing.Department = firstNonEmpty(incoming.Department, existing.Department)
	existing.SourceDepartment = firstNonEmpty(incoming.SourceDepartment, existing.SourceDepartment)
	existing.Career = firstNonEmpty(incoming.Career, existing.Career)
	existing.Post = firstNonEmpty(incoming.Post, existing.Post)
	existing.Homepage = firstNonEmpty(incoming.Homepage, existing.Homepage)
	existing.SourceURL = firstNonEmpty(incoming.SourceURL, existing.SourceURL)
	byKey[incoming.Key] = existing
}

func valueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}

func mustJSON(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
