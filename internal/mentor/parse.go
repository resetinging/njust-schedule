package mentor

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
)

var (
	tagPattern          = regexp.MustCompile(`<[^>]+>`)
	spacePattern        = regexp.MustCompile(`\s+`)
	emailLinkPattern    = regexp.MustCompile(`(?i)href=["']mailto:([^"']+)["']`)
	careerMetaPattern   = regexp.MustCompile(`(?i)<p class="news_meta"><span class="tip2 tip1">([\s\S]*?)</span></p>`)
	careerSuffixPattern = regexp.MustCompile(`\s*[（(][^（）()]*[）)]\s*$`)
	oldNamePattern      = regexp.MustCompile(`(?i)<h1 class="news_title">([\s\S]*?)</h1>`)
	newNamePattern      = regexp.MustCompile(`(?i)<h1 class="names">([\s\S]*?)</h1>`)
)

var departmentAliases = map[string]string{
	"南京理工大学-机械工程学院":     "机械工程学院",
	"化工学院":              "化学与化工学院",
	"计算机科学与工程学院":        "计算机科学与工程学院（人工智能学院、软件学院）",
	"计算机科学与技术学院":        "计算机科学与工程学院（人工智能学院、软件学院）",
	"计算机学院":             "计算机科学与工程学院（人工智能学院、软件学院）",
	"经济管理学院 管理科学与工程系":   "经济管理学院",
	"经济管理学院应用经济学系":      "经济管理学院",
	"能源 与动力工程学院":        "能源与动力工程学院",
	"瞬态物理国家重点实验室":       "瞬态物理全国重点实验室",
	"设计科学与艺术学院":         "设计艺术与传媒学院",
	"微电子学院（集成电路学院）":     "集成电路学院（微电子学院）",
	"材料科学与工程学院":         "材料科学与工程学院/格莱特研究院",
	"公共事务学院":            "公共事务学院（国防教育与国防动员研究院）",
	"安全科学与工程学院（应急管理学院)": "安全科学与工程学院（应急管理学院）",
	"部门机构":              "其他单位",
}

var careerGroupOrder = []string{"正高级", "副高级", "中级", "初级及其他"}

var careerGroupValues = map[string][]string{
	"正高级": {"教授", "研究员", "研究员（自然科学）", "研究员（社会科学）"},
	"副高级": {
		"副教授", "副研究员", "副研究员（自然科学）", "高级工程师",
		"高级实验师", "高级教师", "高级教师（小学）", "其他系列副高级",
	},
	"中级": {
		"讲师", "讲师（高校）", "工程师", "实验师", "技师", "编辑",
	},
	"初级及其他": {
		"助理研究员", "助理研究员(教育管理)", "研究实习员", "其他系列初级",
	},
}

var careerGroups = func() map[string]string {
	groups := map[string]string{}
	for group, values := range careerGroupValues {
		for _, value := range values {
			groups[value] = group
		}
	}
	return groups
}()

func CleanText(value string) string {
	value = regexp.MustCompile(`(?is)<script\b[\s\S]*?</script>|<style\b[\s\S]*?</style>`).ReplaceAllString(value, " ")
	value = tagPattern.ReplaceAllString(value, " ")
	value = html.UnescapeString(value)
	value = strings.ReplaceAll(value, "\u00a0", " ")
	return strings.TrimSpace(spacePattern.ReplaceAllString(value, " "))
}

func NormalizeDepartment(raw string) string {
	value := CleanText(raw)
	if value == "" {
		return "未标注单位"
	}
	if normalized, ok := departmentAliases[value]; ok {
		return normalized
	}
	return value
}

func NormalizeMentorType(raw string) string {
	value := CleanText(raw)
	if value == "" {
		return ""
	}
	labels := make([]string, 0, 2)
	if regexp.MustCompile(`博导|博士|博硕`).MatchString(value) &&
		regexp.MustCompile(`博导|博士研究生导师|博士生导师|博士生指导老师|博士生、硕士生导师|博硕`).MatchString(value) {
		labels = append(labels, "博士生导师")
	}
	if regexp.MustCompile(`硕导|硕士|硕博`).MatchString(value) &&
		regexp.MustCompile(`硕导|硕士研究生导师|硕士生导师|博士生、硕士生导师|硕博`).MatchString(value) {
		labels = append(labels, "硕士生导师")
	}
	if len(labels) > 0 {
		return strings.Join(uniqueStrings(labels), " / ")
	}
	if strings.Contains(value, "校内") {
		return "校内"
	}
	return value
}

func NormalizeCareer(raw string) string {
	value := CleanText(raw)
	switch value {
	case "", "无", "博士生导师", "系主任", "教师":
		return ""
	}
	value = strings.TrimSpace(careerSuffixPattern.ReplaceAllString(value, ""))
	switch value {
	case "", "无", "博士生导师", "系主任", "教师":
		return ""
	default:
		return value
	}
}

func CareerGroup(raw string) string {
	career := NormalizeCareer(raw)
	if career == "" {
		return ""
	}
	if group, ok := careerGroups[career]; ok {
		return group
	}
	return "初级及其他"
}

func CareerGroupOrder() []string {
	return append([]string(nil), careerGroupOrder...)
}

func CareerGroupValues(group string) []string {
	return append([]string(nil), careerGroupValues[group]...)
}

func ValidCareerGroup(group string) bool {
	_, ok := careerGroupValues[group]
	return ok
}

func NormalizeContact(value string) string {
	text := CleanText(value)
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "不可见", "无", "暂无", "未公开", "保密", "--", "-", "n/a", "null":
		return ""
	default:
		return text
	}
}

func NormalizeHomepage(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, " ", "%20"))
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "teacher.njust.edu.cn" {
		return ""
	}
	parsed.Scheme = "https"
	parsed.Host = "teacher.njust.edu.cn"
	return parsed.String()
}

func TeacherKey(siteID, columnID, homepage, name string) string {
	if siteID != "" && columnID != "" {
		return siteID + ":" + columnID
	}
	if homepage != "" {
		return "url:" + homepage
	}
	return "name:" + NormalizeDepartment(name)
}

func ParseDetailHTML(raw string) (Detail, error) {
	raw = strings.TrimSpace(raw)
	valid := regexp.MustCompile(`(?i)id=["']teacherName["']`).MatchString(raw) ||
		regexp.MustCompile(`(?i)class=["']news_title["']`).MatchString(raw) ||
		regexp.MustCompile(`(?i)class=["']teach-name["']`).MatchString(raw)
	if !valid {
		return Detail{}, fmt.Errorf("详情页内容异常")
	}
	oldTemplate := regexp.MustCompile(`(?i)id=["']teacherName["']`).MatchString(raw)
	info := func(label string) string {
		if oldTemplate {
			return extractInfoField(raw, label)
		}
		return extractParagraphField(raw, label)
	}
	email := firstNonEmpty(info("电子邮箱："), extractEmailFallback(raw))
	mentorRaw := ""
	if oldTemplate {
		mentorRaw = extractInfoField(raw, "导师类型/类别：")
	}
	detailName := ""
	if match := oldNamePattern.FindStringSubmatch(raw); len(match) > 1 {
		detailName = CleanText(match[1])
	} else if match := newNamePattern.FindStringSubmatch(raw); len(match) > 1 {
		detailName = CleanText(match[1])
	}
	career := ""
	if match := careerMetaPattern.FindStringSubmatch(raw); len(match) > 1 {
		career = CleanText(match[1])
		if regexp.MustCompile(`导师|硕导|博导`).MatchString(career) {
			career = ""
		}
	}
	return Detail{
		DetailName:        detailName,
		DetailCareer:      NormalizeCareer(career),
		CurrentDepartment: info("目前就职："),
		MentorTypeRaw:     NormalizeContact(mentorRaw),
		MentorType:        NormalizeMentorType(mentorRaw),
		Phone:             NormalizeContact(firstNonEmpty(info("联系电话："), info("电话："))),
		Email:             NormalizeContact(email),
		PostalCode:        NormalizeContact(info("邮编：")),
		WorkUnit:          NormalizeContact(info("工作单位：")),
		Address:           NormalizeContact(info("通讯地址：")),
	}, nil
}

func extractInfoField(raw, label string) string {
	escaped := regexp.QuoteMeta(label)
	patterns := []string{
		`(?i)<li[^>]*class="[^"]*news[^"]*"[^>]*>[\s\S]*?<span class="title"[^>]*>\s*` + escaped + `\s*</span>([\s\S]*?)</li>`,
		`(?i)<span class="title"[^>]*>\s*` + escaped + `\s*</span>([\s\S]*?)</li>`,
	}
	for _, pattern := range patterns {
		if match := regexp.MustCompile(pattern).FindStringSubmatch(raw); len(match) > 1 {
			if value := CleanText(match[1]); value != "" {
				return value
			}
		}
	}
	return ""
}

func extractParagraphField(raw, label string) string {
	escaped := regexp.QuoteMeta(label)
	pattern := `(?i)<p[^>]*class="[^"]*news_text[^"]*"[^>]*>\s*` + escaped + `([\s\S]*?)</p>`
	if match := regexp.MustCompile(pattern).FindStringSubmatch(raw); len(match) > 1 {
		return CleanText(match[1])
	}
	return ""
}

func extractEmailFallback(raw string) string {
	match := emailLinkPattern.FindStringSubmatch(raw)
	if len(match) < 2 {
		return ""
	}
	value, err := url.QueryUnescape(strings.TrimSpace(match[1]))
	if err != nil {
		return CleanText(match[1])
	}
	return CleanText(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
