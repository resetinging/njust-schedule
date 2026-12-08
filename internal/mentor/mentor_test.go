package mentor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeMentorType(t *testing.T) {
	tests := map[string]string{
		"校内 博士生导师":  "博士生导师",
		"硕士研究生导师":   "硕士生导师",
		"博士生、硕士生导师": "博士生导师 / 硕士生导师",
		"博导、硕导":     "博士生导师 / 硕士生导师",
		"校内":        "校内",
		"":          "",
	}
	for input, want := range tests {
		if got := NormalizeMentorType(input); got != want {
			t.Errorf("NormalizeMentorType(%q)=%q want %q", input, got, want)
		}
	}
}

func TestNormalizeCareerAndGroups(t *testing.T) {
	tests := map[string]string{
		"讲师（高校）":      "讲师",
		"研究员（自然科学）":   "研究员",
		"副研究员（自然科学）":  "副研究员",
		"助理研究员(教育管理)": "助理研究员",
		"高级教师（小学）":    "高级教师",
		"无":           "",
		"博士生导师":       "",
		"系主任":         "",
		"教师":          "",
		"其他系列副高级":     "其他系列副高级",
	}
	for input, want := range tests {
		if got := NormalizeCareer(input); got != want {
			t.Errorf("NormalizeCareer(%q)=%q want %q", input, got, want)
		}
	}
	if got := CareerGroup("副教授"); got != "副高级" {
		t.Fatalf("CareerGroup(副教授)=%q", got)
	}
	if got := CareerGroup("助理研究员(教育管理)"); got != "初级及其他" {
		t.Fatalf("CareerGroup(助理研究员)=%q", got)
	}
	if got := CareerGroup("无"); got != "" {
		t.Fatalf("CareerGroup(无)=%q", got)
	}
}

func TestParseDetailHTMLSupportsLegacyAndCurrentTemplates(t *testing.T) {
	legacy := `<html><body>
		<input id="teacherName" value="张三">
		<h1 class="news_title">张三</h1>
		<ul>
			<li class="news"><span class="title">目前就职：</span>计算机学院</li>
			<li class="news"><span class="title">导师类型/类别：</span>校内 硕士生导师</li>
			<li class="news"><span class="title">联系电话：</span>025-12345678</li>
			<li class="news"><span class="title">电子邮箱：</span>zhangsan@njust.edu.cn</li>
		</ul>
	</body></html>`
	detail, err := ParseDetailHTML(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if detail.DetailName != "张三" || detail.MentorType != "硕士生导师" {
		t.Fatalf("unexpected legacy detail: %#v", detail)
	}
	if detail.Phone != "025-12345678" || detail.Email != "zhangsan@njust.edu.cn" {
		t.Fatalf("unexpected contact: %#v", detail)
	}

	current := `<html><body><div class="teach-name"></div>
		<h1 class="names">李四</h1>
		<p class="news_text">电话：13800000000</p>
		<p class="news_text">电子邮箱：lisi@njust.edu.cn</p>
		<p class="news_text">邮编：210094</p>
	</body></html>`
	detail, err = ParseDetailHTML(current)
	if err != nil {
		t.Fatal(err)
	}
	if detail.DetailName != "李四" || detail.Phone != "13800000000" ||
		detail.Email != "lisi@njust.edu.cn" || detail.PostalCode != "210094" {
		t.Fatalf("unexpected current detail: %#v", detail)
	}
}

func TestParseDetailHTMLRejectsProtectionPage(t *testing.T) {
	if _, err := ParseDetailHTML(`<html><title>站点防护</title></html>`); err == nil {
		t.Fatal("expected protection page to be rejected")
	}
}

func TestLoadBaseline(t *testing.T) {
	records, err := LoadBaseline()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3981 {
		t.Fatalf("baseline count=%d want 3981", len(records))
	}
	for _, record := range records {
		if record.TeacherKey == "" || !record.Active {
			t.Fatalf("invalid baseline record: %#v", record)
		}
	}
}

func TestFetchCatalogMergesDirectoryRowsAndAttributes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method=%s", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Form.Get("departmentSearch") == "1" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"collegeId": "7", "fullDepartName": "计算机科学与工程学院"}},
			})
			return
		}
		conditions := r.Form.Get("conditions")
		career := ""
		post := ""
		if strings.Contains(conditions, `"value":"7"`) {
			career, post = "教授", "院长"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total": 1, "pageCount": 1,
			"data": []map[string]any{{
				"siteId": "14", "columnId": "21281", "title": "安蓉",
				"career": career, "post": post, "department": "计算机学院",
				"cnUrl": "https://teacher.njust.edu.cn/cs/ar/list.htm",
			}},
		})
	}))
	defer server.Close()

	client := NewClient()
	client.QueryURL = server.URL
	catalog, err := client.FetchCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Teachers) != 1 {
		t.Fatalf("teachers=%#v", catalog.Teachers)
	}
	got := catalog.Teachers[0]
	if got.Key != "14:21281" || got.Career != "教授" || got.Post != "院长" {
		t.Fatalf("unexpected catalog entry: %#v", got)
	}
	if got.Department != "计算机科学与工程学院（人工智能学院、软件学院）" {
		t.Fatalf("department=%q", got.Department)
	}
}
