package jwc

import (
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	classroomScheduleURL = JWBase + "/kbcx/kbxx_classroom"
	classroomIframeURL   = JWBase + "/kbcx/kbxx_classroom_ifr"
	classroomBuildingURL = JWBase + "/kbcx/getJxlByAjax"
)

type ClassroomBuilding struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ClassroomScheduleEntry struct {
	Room    string   `json:"room"`
	Name    string   `json:"name"`
	Teacher string   `json:"teacher"`
	Weeks   string   `json:"weeks"`
	Classes []string `json:"classes"`
	Day     int      `json:"day"`
	Start   int      `json:"start"`
	End     int      `json:"end"`
}

type classroomPage struct {
	form parsedForm
}

var classroomWeekPattern = regexp.MustCompile(`[(（]([^()（）]*(?:周|第)[^()（）]*)[)）]`)
var classroomRoomPattern = regexp.MustCompile(`(?:[ⅠⅡⅢⅣⅤⅥⅦⅧⅨⅩIVX]+[-－]?[A-Z]?\d{2,4}|[A-Za-z]+[-－]?\d{2,4}|[一二三四五六七八九十]+教.*\d{2,4})`)
var classListPattern = regexp.MustCompile(`[,，、]+`)

func CampusCode(campus string) string {
	if strings.TrimSpace(campus) == "江阴" {
		return "4y"
	}
	return "01"
}

func (c *Client) ClassroomBuildings(ctx context.Context, campus, semester string) ([]ClassroomBuilding, error) {
	page, err := c.openClassroomPage(ctx)
	if err != nil {
		return nil, err
	}
	values := cloneValues(page.form.Values)
	values.Set("xqid", CampusCode(campus))
	if strings.TrimSpace(semester) != "" {
		values.Set("xnxqh", strings.TrimSpace(semester))
	}
	resp, err := c.request(ctx, http.MethodPost, classroomBuildingURL, values)
	if err != nil {
		return nil, err
	}
	raw, err := readResponse(resp)
	if err != nil {
		return nil, err
	}
	if c.isLoginPage(resp, raw) {
		return nil, ErrSessionExpired
	}
	return parseClassroomBuildings(raw)
}

func parseClassroomBuildings(raw []byte) ([]ClassroomBuilding, error) {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("解析教学楼列表: %w", err)
	}
	buildings := make([]ClassroomBuilding, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		id := classroomJSONValue(row["dm"])
		name := classroomJSONValue(row["dmmc"])
		if id == "" || name == "" || seen[id] {
			continue
		}
		seen[id] = true
		buildings = append(buildings, ClassroomBuilding{ID: id, Name: name})
	}
	return buildings, nil
}

func classroomJSONValue(value any) string {
	if value == nil {
		return ""
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "<nil>" {
		return ""
	}
	return text
}

func (c *Client) ClassroomSchedule(ctx context.Context, campus, buildingID string, semester string, week, jc1, jc2 int) ([]ClassroomScheduleEntry, error) {
	if buildingID == "" {
		return nil, fmt.Errorf("教学楼编号为空")
	}
	page, err := c.openClassroomPage(ctx)
	if err != nil {
		return nil, err
	}
	if week < 1 || week > 30 {
		week = 1
	}
	if jc1 < 1 || jc1 > 13 || jc2 < jc1 || jc2 > 13 {
		jc1, jc2 = 1, 13
	}
	values := cloneValues(page.form.Values)
	for key, value := range map[string]string{
		"xnxqh": strings.TrimSpace(semester),
		"skyx":  "",
		"xqid":  CampusCode(campus),
		"jzwid": strings.TrimSpace(buildingID),
		"zc1":   strconv.Itoa(week),
		"zc2":   strconv.Itoa(week),
		"xq":    "1",
		"xq2":   "7",
		"jc1":   strconv.Itoa(jc1),
		"jc2":   strconv.Itoa(jc2),
	} {
		values.Set(key, value)
	}
	resp, err := c.request(ctx, http.MethodPost, classroomIframeURL, values)
	if err != nil {
		return nil, err
	}
	raw, err := readResponse(resp)
	if err != nil {
		return nil, err
	}
	if c.isLoginPage(resp, raw) {
		return nil, ErrSessionExpired
	}
	doc, err := parseDocument(raw)
	if err != nil {
		return nil, fmt.Errorf("解析教室课表: %w", err)
	}
	return parseClassroomScheduleDocument(doc, jc1, jc2), nil
}

func (c *Client) openClassroomPage(ctx context.Context) (classroomPage, error) {
	resp, err := c.request(ctx, http.MethodGet, classroomScheduleURL, nil)
	if err != nil {
		return classroomPage{}, err
	}
	raw, err := readResponse(resp)
	if err != nil {
		return classroomPage{}, err
	}
	if c.isLoginPage(resp, raw) {
		return classroomPage{}, ErrSessionExpired
	}
	doc, err := parseDocument(raw)
	if err != nil {
		return classroomPage{}, fmt.Errorf("解析教室课表查询页: %w", err)
	}
	form := doc.Find("form[name='Form1']").First()
	if form.Length() == 0 {
		form = doc.Find("form").First()
	}
	if form.Length() == 0 {
		return classroomPage{}, fmt.Errorf("教室课表页未找到查询表单")
	}
	parsed := parseForm(form)
	if err := validatePostForm(parsed); err != nil {
		return classroomPage{}, err
	}
	if _, err := resolveFormURL(resp.Request.URL.String(), parsed.Action); err != nil {
		return classroomPage{}, err
	}
	return classroomPage{form: parsed}, nil
}

func parseClassroomScheduleDocument(doc *goquery.Document, minSection, maxSection int) []ClassroomScheduleEntry {
	grid := doc.Find("table#kbtable").First()
	if grid.Length() == 0 {
		return nil
	}
	rows := grid.Find("tr")
	if rows.Length() < 2 {
		return nil
	}
	columns := map[int]int{}
	rows.First().Find("td,th").Each(func(index int, cell *goquery.Selection) {
		text := strings.TrimSpace(cell.Text())
		day := 0
		for offset, weekday := range weekdayRunes {
			if strings.ContainsRune(text, weekday) {
				day = offset + 1
				break
			}
		}
		if day == 0 {
			return
		}
		colspan := 1
		if raw, ok := cell.Attr("colspan"); ok {
			if value, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && value > 0 {
				colspan = value
			}
		}
		for offset := 0; offset < colspan; offset++ {
			columns[index+offset] = day
		}
	})

	var entries []ClassroomScheduleEntry
	rows.Slice(1, rows.Length()).Each(func(_ int, row *goquery.Selection) {
		cells := row.Find("td,th")
		if cells.Length() < 2 {
			return
		}
		label := strings.TrimSpace(cells.Eq(0).Text())
		section, found := classroomSectionRange(label)
		if !found {
			return
		}
		if maxSection > 0 && section[0] > maxSection {
			return
		}
		if minSection > 0 && section[1] < minSection {
			return
		}
		cells.Each(func(index int, cell *goquery.Selection) {
			if index == 0 {
				return
			}
			day := columns[index]
			if day == 0 {
				return
			}
			for _, entry := range parseClassroomCell(cell, day, section[0], section[1]) {
				if entry.Name == "" {
					continue
				}
				if minSection > 0 && entry.Start < minSection {
					entry.Start = minSection
				}
				if maxSection > 0 && entry.End > maxSection {
					entry.End = maxSection
				}
				if entry.Start <= entry.End {
					entries = append(entries, entry)
				}
			}
		})
	})
	return dedupeClassroomEntries(entries)
}

func classroomSectionRange(label string) ([2]int, bool) {
	for _, period := range bigPeriodRanges {
		if strings.Contains(label, period.label) {
			return [2]int{period.start, period.end}, true
		}
	}
	for _, match := range regexp.MustCompile(`(\d{1,2})\s*[-~至]\s*(\d{1,2})`).FindAllStringSubmatch(label, -1) {
		start, _ := strconv.Atoi(match[1])
		end, _ := strconv.Atoi(match[2])
		if start >= 1 && end >= start && end <= 14 {
			return [2]int{start, end}, true
		}
	}
	return [2]int{}, false
}

func parseClassroomCell(cell *goquery.Selection, day, defaultStart, defaultEnd int) []ClassroomScheduleEntry {
	details := cell.Find(".kbcontent1, .kbcontent")
	if details.Length() == 0 {
		details = cell
	}
	var entries []ClassroomScheduleEntry
	details.Each(func(_ int, detail *goquery.Selection) {
		htmlValue, _ := detail.Html()
		htmlValue = regexp.MustCompile(`(?i)<br\s*/?>`).ReplaceAllString(htmlValue, "\x01")
		segments := splitClassroomSegments(htmlValue)
		if len(segments) == 0 {
			return
		}
		for _, block := range groupClassroomSegments(segments) {
			entry := parseClassroomBlock(block, day, defaultStart, defaultEnd)
			if entry.Name != "" {
				entries = append(entries, entry)
			}
		}
	})
	return entries
}

func splitClassroomSegments(raw string) []string {
	fragmentDoc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return nil
	}
	text := fragmentDoc.Text()
	text = stdhtml.UnescapeString(text)
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = strings.ReplaceAll(text, "\r", "\n")
	parts := strings.Split(text, "\x01")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		for _, line := range strings.Split(part, "\n") {
			if value := strings.Join(strings.Fields(line), " "); value != "" {
				out = append(out, value)
			}
		}
	}
	return out
}

func groupClassroomSegments(segments []string) [][]string {
	if len(segments) == 0 {
		return nil
	}
	if len(segments) <= 6 {
		return [][]string{segments}
	}
	blocks := make([][]string, 0, (len(segments)+4)/5)
	for _, segment := range segments {
		startNew := len(blocks) == 0
		if !startNew {
			current := blocks[len(blocks)-1]
			hasWeek := false
			for _, value := range current {
				if classroomWeekPattern.MatchString(value) || strings.Contains(value, "周") {
					hasWeek = true
					break
				}
			}
			startNew = hasWeek && classroomRoomPattern.MatchString(segment)
			if len(current) >= 8 {
				startNew = true
			}
		}
		if startNew {
			blocks = append(blocks, []string{})
		}
		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], segment)
	}
	return blocks
}

func parseClassroomBlock(segments []string, day, defaultStart, defaultEnd int) ClassroomScheduleEntry {
	entry := ClassroomScheduleEntry{Day: day, Start: defaultStart, End: defaultEnd, Classes: []string{}}
	weekIndex := -1
	for index, segment := range segments {
		if classroomWeekPattern.MatchString(segment) {
			weekIndex = index
			entry.Weeks = strings.TrimSpace(classroomWeekPattern.FindStringSubmatch(segment)[1])
			break
		}
		if strings.Contains(segment, "周") {
			weekIndex = index
			entry.Weeks = strings.Trim(segment, "()（） ")
			break
		}
	}
	for index, segment := range segments {
		if index == weekIndex {
			continue
		}
		if entry.Room == "" && classroomRoomPattern.MatchString(segment) {
			entry.Room = segment
			continue
		}
	}
	for index, segment := range segments {
		if index == weekIndex || segment == entry.Room {
			continue
		}
		if entry.Name == "" {
			entry.Name = segment
			continue
		}
		if entry.Teacher == "" && !looksLikeClassList(segment) {
			entry.Teacher = segment
			continue
		}
		if looksLikeClassList(segment) {
			entry.Classes = splitClassNames(segment)
		}
	}
	if entry.Name == "" {
		return ClassroomScheduleEntry{}
	}
	if entry.Start == 0 {
		entry.Start = defaultStart
	}
	if entry.End == 0 {
		entry.End = defaultEnd
	}
	return entry
}

func looksLikeClassList(value string) bool {
	parts := classListPattern.Split(strings.TrimSpace(value), -1)
	if len(parts) <= 1 {
		return false
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, err := strconv.ParseInt(strings.TrimSpace(strings.SplitN(part, "班", 2)[0]), 10, 64); err != nil {
			return false
		}
	}
	return true
}

func splitClassNames(value string) []string {
	parts := classListPattern.Split(strings.TrimSpace(value), -1)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func dedupeClassroomEntries(values []ClassroomScheduleEntry) []ClassroomScheduleEntry {
	seen := map[string]bool{}
	out := make([]ClassroomScheduleEntry, 0, len(values))
	for _, value := range values {
		key := strings.Join([]string{
			value.Room, value.Name, value.Teacher, value.Weeks,
			strconv.Itoa(value.Day), strconv.Itoa(value.Start), strconv.Itoa(value.End),
		}, "\x00")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}

func cloneValues(values url.Values) url.Values {
	out := url.Values{}
	for key, list := range values {
		out[key] = append([]string(nil), list...)
	}
	return out
}
