package jwc

import (
	"strings"
	"testing"
)

func TestParseClassroomBuildings(t *testing.T) {
	values, err := parseClassroomBuildings([]byte(`[
		{"dm":"01","dmmc":"Ⅰ教学楼"},
		{"dm":"02","dmmc":"Ⅱ教学楼"},
		{"dm":"01","dmmc":"Ⅰ教学楼"}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0].ID != "01" || values[0].Name != "Ⅰ教学楼" {
		t.Fatalf("unexpected buildings: %#v", values)
	}
}

func TestParseClassroomScheduleDocument(t *testing.T) {
	html := `<html><body><table id="kbtable">
		<tr><th>节次</th><th>星期一</th><th>星期二</th></tr>
		<tr>
			<td>第一大节</td>
			<td>
				<div class="kbcontent">I-A101<br>高等数学<br>张三<br>(1-16周)<br>9241019601,9241019602</div>
				<div class="kbcontent">I-A103<br>大学物理<br>王五<br>(3-12周)<br>9241019603</div>
			</td>
			<td><div class="kbcontent">I-A102<br>大学英语<br>李四<br>(2-8周)</div></td>
		</tr>
	</table></body></html>`
	doc, err := parseDocument([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	values := parseClassroomScheduleDocument(doc, 1, 13)
	if len(values) != 3 {
		t.Fatalf("entries=%#v", values)
	}
	first := values[0]
	if first.Room != "I-A101" || first.Name != "高等数学" || first.Teacher != "张三" ||
		first.Weeks != "1-16周" || first.Day != 1 || first.Start != 1 || first.End != 3 {
		t.Fatalf("unexpected first entry: %#v", first)
	}
	if len(first.Classes) != 2 || first.Classes[0] != "9241019601" {
		t.Fatalf("unexpected classes: %#v", first.Classes)
	}
	if !strings.Contains(values[1].Name, "大学物理") && !strings.Contains(values[2].Name, "大学物理") {
		t.Fatalf("missing second course in cell: %#v", values)
	}
}
