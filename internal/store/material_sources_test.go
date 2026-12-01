package store

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMaterialSourceStatsAggregatesCoursesWithoutIdentity(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TRIM\\(student_id\\),k,COALESCE\\(v,''\\).*FROM user_settings").
		WillReturnRows(sqlmock.NewRows([]string{"student_id", "k", "v"}).
			AddRow("924100000001", "profile", `{"base":{"college":"计算机学院","major":"计算机类"}}`).
			AddRow("924100000001", "programme", `{"courses":[{"code":"001","name":"编译原理","dept":"计算机学院"},{"code":"002","name":"计算机组成","dept":"计算机学院"}]}`).
			AddRow("924100000002", "profile", `{"base":{"college":"计算机学院","major":"软件工程"}}`).
			AddRow("924100000002", "programme", `{"courses":[{"code":"001","name":"编译原理","dept":"计算机学院"}]}`))

	stats, err := New(db).MaterialSourceStats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.Users != 2 || stats.UsersWithProfile != 2 || stats.UsersWithProgramme != 2 {
		t.Fatalf("unexpected user stats: %#v", stats)
	}
	if len(stats.Courses) != 2 {
		t.Fatalf("courses=%#v", stats.Courses)
	}
	var compiler *MaterialSourceCourse
	for i := range stats.Courses {
		if stats.Courses[i].Name == "编译原理" {
			compiler = &stats.Courses[i]
		}
	}
	if compiler == nil || compiler.UserCount != 2 || len(compiler.Majors) != 2 ||
		len(compiler.Colleges) != 1 || compiler.Colleges[0] != "计算机学院" {
		t.Fatalf("compiler stats=%#v", compiler)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMaterialSourceStatsFallsBackToIdentityCollege(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TRIM\\(student_id\\),k,COALESCE\\(v,''\\).*FROM user_settings").
		WillReturnRows(sqlmock.NewRows([]string{"student_id", "k", "v"}).
			AddRow("924100000003", "profile", `{"base":{"college":"","major":""},"identity":{"dept":"自动化学院"}}`).
			AddRow("924100000003", "programme", `{"courses":[{"code":"003","name":"自动控制原理"}]}`))

	stats, err := New(db).MaterialSourceStats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Courses) != 1 || len(stats.Courses[0].Colleges) != 1 ||
		stats.Courses[0].Colleges[0] != "自动化学院" {
		t.Fatalf("unexpected stats: %#v", stats)
	}
}
