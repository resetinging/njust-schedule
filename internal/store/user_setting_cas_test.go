package store

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompareAndSetUserSettingUpdatesMatchingValue(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT v FROM user_settings").
		WithArgs("sid", "document").
		WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(`{"version":1}`))
	mock.ExpectExec("UPDATE user_settings SET v=").
		WithArgs(`{"version":2}`, "sid", "document").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	applied, err := New(db).CompareAndSetUserSetting(
		context.Background(), "sid", "document", `{"version":1}`, `{"version":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("expected update to apply")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCompareAndSetUserSettingRejectsStaleValue(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT v FROM user_settings").
		WithArgs("sid", "document").
		WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(`{"version":2}`))
	mock.ExpectCommit()

	applied, err := New(db).CompareAndSetUserSetting(
		context.Background(), "sid", "document", `{"version":1}`, `{"version":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("stale update must be rejected")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCompareAndSetUserSettingCreatesMissingValue(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT v FROM user_settings").
		WithArgs("sid", "document").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO user_settings").
		WithArgs("sid", "document", `{"version":1}`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	applied, err := New(db).CompareAndSetUserSetting(
		context.Background(), "sid", "document", "", `{"version":1}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("expected insert to apply")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
