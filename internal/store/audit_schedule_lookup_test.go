package store

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAuditScheduleLookupTeacher(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("FROM audit_courses WHERE semester=\\? AND FIND_IN_SET").
		WithArgs("2026-2027-1", "张三", 500).
		WillReturnRows(sqlmock.NewRows([]string{
			"course_name", "class_info", "teacher", "classroom", "day_of_week", "start_period", "end_period", "weeks",
		}).AddRow("高等数学", "01班", "张三", "Ⅰ-A101", 1, 1, 2, "1-16"))
	values, err := New(db).AuditScheduleLookup(context.Background(), "2026-2027-1", "teacher", "张三", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || values[0].Classroom != "Ⅰ-A101" || values[0].Teacher != "张三" {
		t.Fatalf("unexpected values: %#v", values)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuditScheduleLookupRoomFallsBackToPartialMatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("FROM audit_courses WHERE semester=\\? AND FIND_IN_SET").
		WithArgs("2026-2027-1", "A101", 500).
		WillReturnRows(sqlmock.NewRows([]string{
			"course_name", "class_info", "teacher", "classroom", "day_of_week", "start_period", "end_period", "weeks",
		}))
	mock.ExpectQuery(regexp.QuoteMeta("FROM audit_courses WHERE semester=? AND classroom LIKE ?")).
		WithArgs("2026-2027-1", "%A101%", 500).
		WillReturnRows(sqlmock.NewRows([]string{
			"course_name", "class_info", "teacher", "classroom", "day_of_week", "start_period", "end_period", "weeks",
		}).AddRow("大学物理", "02班", "李四", "Ⅳ-A101", 2, 3, 4, "1-16"))
	values, err := New(db).AuditScheduleLookup(context.Background(), "2026-2027-1", "classroom", "A101", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || values[0].Classroom != "Ⅳ-A101" {
		t.Fatalf("unexpected values: %#v", values)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
