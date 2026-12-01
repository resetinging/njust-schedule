package httpapi

import "testing"

func TestValidateScheduleCustomizations(t *testing.T) {
	courses := []scheduleCustomCourse{{
		ID: "c1", Name: "自习", Teacher: " 张三 ", Classroom: "A101",
		Day: 1, Start: 1, End: 2, Weeks: "1-16", WeekType: 0,
		Note: "  教材 ",
		WeeklyNotes: map[string]string{
			"3": "第三章",
		},
		CourseType: "自定义",
	}}
	overrides := map[string]scheduleCourseOverride{
		" key ": {
			Name: "高等数学（本地）", Teacher: "李四", Classroom: "B202",
			Day: 2, Start: 3, End: 4, Weeks: "1-8", WeekType: 1,
			WeeklyNotes: map[string]string{"2": "第二章"},
		},
	}
	if err := validateScheduleCustomizations(courses, overrides); err != nil {
		t.Fatal(err)
	}
	if courses[0].Teacher != "张三" || courses[0].Note != "教材" {
		t.Fatalf("course was not normalized: %#v", courses[0])
	}
	if _, ok := overrides["key"]; !ok {
		t.Fatalf("override key was not normalized: %#v", overrides)
	}
}

func TestValidateScheduleCustomizationsRejectsInvalidData(t *testing.T) {
	cases := [][]scheduleCustomCourse{
		{{ID: "", Name: "课程", Day: 1, Start: 1, End: 2}},
		{{ID: "c1", Name: "课程", Day: 0, Start: 1, End: 2}},
		{{ID: "c1", Name: "课程", Day: 1, Start: 3, End: 2}},
		{{ID: "c1", Name: "课程", Day: 1, Start: 1, End: 2, WeeklyNotes: map[string]string{"0": "x"}}},
		{
			{ID: "c1", Name: "课程一", Day: 1, Start: 1, End: 2},
			{ID: "c1", Name: "课程二", Day: 2, Start: 1, End: 2},
		},
	}
	for _, courses := range cases {
		if err := validateScheduleCustomizations(courses, nil); err == nil {
			t.Fatalf("expected validation error for %#v", courses)
		}
	}
}
