package migrate

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func completeSchemaRows() *sqlmock.Rows {
	return schemaRowsForVersion(Version)
}

func schemaRowsForVersion(version string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"TABLE_NAME", "COLUMN_NAME"}).AddRow("settings", "k").AddRow("settings", "v").AddRow("schema_migrations", "version")
	seen := map[string]bool{"settings.k": true, "settings.v": true, "schema_migrations.version": true}
	for _, column := range requiredColumns {
		if version == BaselineVersion && (column.table == generalEducationTable || column.table == campusServicesTable || column.table == campusServiceLeadsTable) {
			continue
		}
		if version == generalEducationVersion && (column.table == campusServicesTable || column.table == campusServiceLeadsTable) {
			continue
		}
		if version == campusServicesVersion && column.table == campusServicesTable {
			switch column.name {
			case "contact_type", "contact_value", "contact_note":
				continue
			}
		}
		if column.table == campusServicesTable && column.name == "offer_plans" &&
			version != campusServiceOfferPlansVersion &&
			version != campusServiceSecondaryContactVersion &&
			version != mentorDirectoryVersion &&
			version != splashAdVersion &&
			version != materialDiscountVersion {
			continue
		}
		if column.table == campusServicesTable &&
			(column.name == "secondary_contact_type" || column.name == "secondary_contact_value") &&
			version != campusServiceSecondaryContactVersion &&
			version != mentorDirectoryVersion &&
			version != splashAdVersion &&
			version != materialDiscountVersion {
			continue
		}
		if column.table == mentorsTable && version != mentorDirectoryVersion &&
			version != splashAdVersion && version != materialDiscountVersion {
			continue
		}
		if column.table == splashAdTable && version != splashAdVersion && version != materialDiscountVersion {
			continue
		}
		if column.table == campusMaterialsTable &&
			(column.name == "original_price_cents" || column.name == "discount_price_cents") &&
			version != materialDiscountVersion {
			continue
		}
		key := column.table + "." + column.name
		if !seen[key] {
			rows.AddRow(column.table, column.name)
			seen[key] = true
		}
	}
	return rows
}

func completeIndexRows() *sqlmock.Rows {
	return indexRowsForVersion(Version)
}

func indexRowsForVersion(version string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"TABLE_NAME", "INDEX_NAME", "COLUMN_NAME", "NON_UNIQUE"})
	for _, index := range indexes {
		if version == BaselineVersion && (index.table == generalEducationTable || index.table == campusServicesTable || index.table == campusServiceLeadsTable) {
			continue
		}
		if version == generalEducationVersion && (index.table == campusServicesTable || index.table == campusServiceLeadsTable) {
			continue
		}
		if index.table == mentorsTable && version != mentorDirectoryVersion &&
			version != splashAdVersion && version != materialDiscountVersion {
			continue
		}
		nonUnique := 1
		if strings.HasPrefix(index.name, "uq_") {
			nonUnique = 0
		}
		for _, column := range strings.Split(index.columns, ",") {
			rows.AddRow(index.table, index.name, column, nonUnique)
		}
	}
	return rows
}

func TestVerifyReportsMissingSchema(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME", "COLUMN_NAME"}).AddRow("settings", "k"))
	err = Verify(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "数据库结构未迁移") || !strings.Contains(err.Error(), "表 courses") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRequiresMigrationVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").WillReturnRows(completeSchemaRows())
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").WillReturnRows(completeIndexRows())
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).WithArgs(Version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	err = Verify(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "数据库缺少迁移版本") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyRejectsMalformedUniqueIndex(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").WillReturnRows(completeSchemaRows())
	expectTextColumns(mock)
	rows := completeIndexRows()
	rows.AddRow("usage_events", "uq_usage_events_event_key", "extra_column", 0)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").WillReturnRows(rows)
	err = Verify(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "数据库索引未迁移或定义不匹配") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUniqueKeyCleanupNormalizesAndDeduplicates(t *testing.T) {
	statements := strings.Join(uniqueKeyCleanupStatements(), "\n")
	for _, expected := range []string{
		"DELETE stale FROM `audit_favorites`",
		"COALESCE(stale.`student_id`,'')=COALESCE(fresh.`student_id`,'')",
		"UPDATE `reminder_tasks` SET `student_id`=COALESCE(`student_id`,'')",
	} {
		if !strings.Contains(statements, expected) {
			t.Fatalf("cleanup statements missing %q:\n%s", expected, statements)
		}
	}
	if strings.Contains(statements, "usage_events") {
		t.Fatalf("usage_events must use indexed temporary-table cleanup:\n%s", statements)
	}
}

func TestUsageEventDedupeUsesIndexedTemporaryTable(t *testing.T) {
	statements := strings.Join(usageEventDedupeStatements(), "\n")
	for _, expected := range []string{
		"DROP TEMPORARY TABLE IF EXISTS `usage_event_key_duplicates`",
		"SET `event_key`=CONCAT('legacy-',`id`)",
		"CREATE TEMPORARY TABLE `usage_event_key_duplicates`",
		"HAVING COUNT(*)>1",
		"JOIN `usage_event_key_duplicates` fresh",
		"stale.`id`<fresh.`keep_id`",
	} {
		if !strings.Contains(statements, expected) {
			t.Fatalf("dedupe statements missing %q:\n%s", expected, statements)
		}
	}
	if strings.Contains(statements, "`usage_events` stale JOIN `usage_events` fresh") {
		t.Fatalf("unsafe unindexed self join returned:\n%s", statements)
	}
}

func TestIndexDefinitionDetectsMismatchedDefinition(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
		WithArgs("usage_events", "uq_usage_events_event_key").
		WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}).
			AddRow("event_key", 1).
			AddRow("event_name", 1))

	exists, matches, err := indexDefinition(
		context.Background(), db, "usage_events",
		"uq_usage_events_event_key", "event_key", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !exists || matches {
		t.Fatalf("exists=%v matches=%v, want existing mismatch", exists, matches)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestIndexDefinitionAcceptsExpectedUniqueIndex(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
		WithArgs("usage_events", "uq_usage_events_event_key").
		WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}).
			AddRow("event_key", 0))

	exists, matches, err := indexDefinition(
		context.Background(), db, "usage_events",
		"uq_usage_events_event_key", "event_key", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !exists || !matches {
		t.Fatalf("exists=%v matches=%v, want matching unique index", exists, matches)
	}
}

func TestVerifyRejectsNarrowClassInfo(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").WillReturnRows(completeSchemaRows())
	mock.ExpectQuery("SELECT DATA_TYPE").WithArgs("audit_courses").WillReturnRows(sqlmock.NewRows([]string{"DATA_TYPE"}).AddRow("varchar"))
	err = Verify(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "class_info 必须为 TEXT") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func expectTextColumns(mock sqlmock.Sqlmock) {
	for _, table := range []string{"audit_courses", "audit_favorites"} {
		mock.ExpectQuery("SELECT DATA_TYPE").WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"DATA_TYPE"}).AddRow("text"))
	}
}

func expectLockRelease(mock sqlmock.Sqlmock) {
	mock.ExpectExec("SELECT RELEASE_LOCK").WithArgs(lockName).WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestEnsureAppliesRegisteredSafeMigrationFromBaseline(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(BaselineVersion))
	mock.ExpectQuery("SELECT GET_LOCK").
		WithArgs(lockName).
		WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT version FROM schema_migrations")).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(BaselineVersion))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(BaselineVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(BaselineVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(BaselineVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectExec(regexp.QuoteMeta(generalEducationCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	for _, index := range indexes {
		if index.table != generalEducationTable {
			continue
		}
		mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
			WithArgs(index.table, index.name).
			WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}))
		kind := "INDEX"
		if strings.HasPrefix(index.name, "uq_") {
			kind = "UNIQUE INDEX"
		}
		statement := fmt.Sprintf("CREATE %s `%s` ON `%s` (%s)", kind, index.name, index.table, quoteColumns(index.columns))
		mock.ExpectExec(regexp.QuoteMeta(statement)).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(generalEducationVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(generalEducationVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(generalEducationVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(generalEducationVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(regexp.QuoteMeta(campusServicesCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(campusServiceLeadsCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	for _, index := range indexes {
		if index.table != campusServicesTable && index.table != campusServiceLeadsTable {
			continue
		}
		mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
			WithArgs(index.table, index.name).
			WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}))
		kind := "INDEX"
		if strings.HasPrefix(index.name, "uq_") {
			kind = "UNIQUE INDEX"
		}
		statement := fmt.Sprintf("CREATE %s `%s` ON `%s` (%s)", kind, index.name, index.table, quoteColumns(index.columns))
		mock.ExpectExec(regexp.QuoteMeta(statement)).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(campusServicesVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(campusServicesVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(campusServicesVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(campusServicesVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	for _, column := range requiredColumns {
		if column.table != campusServicesTable {
			continue
		}
		switch column.name {
		case "contact_type", "contact_value", "contact_note":
			mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM information_schema.COLUMNS").
				WithArgs(campusServicesTable, column.name).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			statement := fmt.Sprintf(
				"ALTER TABLE `%s` ADD COLUMN `%s` %s",
				column.table, column.name, column.definition,
			)
			mock.ExpectExec(regexp.QuoteMeta(statement)).
				WillReturnResult(sqlmock.NewResult(0, 0))
		}
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(campusServiceContactVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(campusServiceContactVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(campusServiceContactVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(campusServiceContactVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectExec(regexp.QuoteMeta(campusMaterialsCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(campusMaterialTagsCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	for _, index := range indexes {
		if index.table != campusMaterialsTable && index.table != campusMaterialTagsTable {
			continue
		}
		mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
			WithArgs(index.table, index.name).
			WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}))
		kind := "INDEX"
		if strings.HasPrefix(index.name, "uq_") {
			kind = "UNIQUE INDEX"
		}
		statement := fmt.Sprintf("CREATE %s `%s` ON `%s` (%s)", kind, index.name, index.table, quoteColumns(index.columns))
		mock.ExpectExec(regexp.QuoteMeta(statement)).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM campus_materials")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	for range campusMaterialSeed {
		mock.ExpectExec("INSERT INTO campus_materials").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO campus_material_tags").
			WillReturnResult(sqlmock.NewResult(1, 1))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT IGNORE INTO settings")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(campusMaterialsVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(campusMaterialsVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(campusMaterialsVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(campusMaterialsVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM information_schema.COLUMNS").
		WithArgs(campusServicesTable, "offer_plans").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta("ALTER TABLE `campus_services` ADD COLUMN `offer_plans` MEDIUMTEXT NULL")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(campusServiceOfferPlansVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(campusServiceOfferPlansVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(campusServiceOfferPlansVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(campusServiceOfferPlansVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	for _, name := range []string{"secondary_contact_type", "secondary_contact_value"} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM information_schema.COLUMNS").
			WithArgs(campusServicesTable, name).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		definition := "VARCHAR(16) NOT NULL DEFAULT ''"
		if name == "secondary_contact_value" {
			definition = "VARCHAR(120) NOT NULL DEFAULT ''"
		}
		mock.ExpectExec(regexp.QuoteMeta("ALTER TABLE `campus_services` ADD COLUMN `" + name + "` " + definition)).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(campusServiceSecondaryContactVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(campusServiceSecondaryContactVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(campusServiceSecondaryContactVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(campusServiceSecondaryContactVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectExec(regexp.QuoteMeta(mentorsCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	for _, index := range indexes {
		if index.table != mentorsTable {
			continue
		}
		mock.ExpectQuery("SELECT COLUMN_NAME,NON_UNIQUE").
			WithArgs(index.table, index.name).
			WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "NON_UNIQUE"}))
		kind := "INDEX"
		if strings.HasPrefix(index.name, "uq_") {
			kind = "UNIQUE INDEX"
		}
		statement := fmt.Sprintf("CREATE %s `%s` ON `%s` (%s)", kind, index.name, index.table, quoteColumns(index.columns))
		mock.ExpectExec(regexp.QuoteMeta(statement)).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(mentorDirectoryVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(mentorDirectoryVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(mentorDirectoryVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(mentorDirectoryVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectExec(regexp.QuoteMeta(splashAdCreateTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT IGNORE INTO app_splash_ad
		(id,enabled,button_text,button_target,duration_seconds)
		VALUES (1,0,'进入首页看看','schedule',5)`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(splashAdVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(splashAdVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(splashAdVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(splashAdVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	for _, name := range []string{"original_price_cents", "discount_price_cents"} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM information_schema.COLUMNS").
			WithArgs(campusMaterialsTable, name).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec(regexp.QuoteMeta("ALTER TABLE `campus_materials` ADD COLUMN `" + name + "` INT NOT NULL DEFAULT 0")).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE campus_materials
		SET original_price_cents=price_cents
		WHERE original_price_cents<=0 AND price_cents>0`)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE campus_materials
		SET discount_price_cents=price_cents
		WHERE discount_price_cents<=0 AND price_cents>0`)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())")).
		WithArgs(materialDiscountVersion).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(materialDiscountVersion))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(materialDiscountVersion))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(materialDiscountVersion).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	expectLockRelease(mock)

	applied, err := Ensure(context.Background(), db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 9 || applied[0] != generalEducationVersion ||
		applied[1] != campusServicesVersion ||
		applied[2] != campusServiceContactVersion ||
		applied[3] != campusMaterialsVersion ||
		applied[4] != campusServiceOfferPlansVersion ||
		applied[5] != campusServiceSecondaryContactVersion ||
		applied[6] != mentorDirectoryVersion ||
		applied[7] != splashAdVersion ||
		applied[8] != materialDiscountVersion {
		t.Fatalf("applied = %#v, want [%s %s %s %s %s %s %s %s %s]",
			applied, generalEducationVersion, campusServicesVersion,
			campusServiceContactVersion, campusMaterialsVersion,
			campusServiceOfferPlansVersion, campusServiceSecondaryContactVersion,
			mentorDirectoryVersion, splashAdVersion, materialDiscountVersion)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureSkipsLockWhenSchemaIsReady(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(Version))
	expectTextColumns(mock)
	mock.ExpectQuery("SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE").
		WillReturnRows(indexRowsForVersion(Version))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).
		WithArgs(Version).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	applied, err := Ensure(context.Background(), db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("applied = %#v, want no migrations", applied)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureDoesNotRepairBrokenRecordedVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(BaselineVersion))
	mock.ExpectQuery("SELECT GET_LOCK").
		WithArgs(lockName).
		WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT version FROM schema_migrations")).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(Version))
	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(schemaRowsForVersion(BaselineVersion))
	expectLockRelease(mock)

	applied, err := Ensure(context.Background(), db, nil, nil)
	if err == nil || len(applied) != 0 || !strings.Contains(err.Error(), "结构异常") {
		t.Fatalf("applied=%#v err=%v", applied, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureRequiresManualMigrationForUnknownBaseline(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT TABLE_NAME,COLUMN_NAME").
		WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME", "COLUMN_NAME"}).AddRow("settings", "k"))
	mock.ExpectQuery("SELECT GET_LOCK").
		WithArgs(lockName).
		WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT version FROM schema_migrations")).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow("0001_student_id"))
	expectLockRelease(mock)

	applied, err := Ensure(context.Background(), db, nil, nil)
	if err == nil || len(applied) != 0 || !strings.Contains(err.Error(), "非安全或未知迁移状态") {
		t.Fatalf("applied=%#v err=%v", applied, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAutoSafeMigrationRequiresKnownBaseline(t *testing.T) {
	if _, ok := nextAutoSafeMigration(map[string]bool{Version: true}); ok {
		t.Fatal("unexpected safe migration after current version")
	}
	if _, ok := nextAutoSafeMigration(map[string]bool{"0001_student_id": true}); ok {
		t.Fatal("unexpected safe migration without baseline")
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{BaselineVersion: true}); !ok || migration.to != generalEducationVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{generalEducationVersion: true}); !ok || migration.to != campusServicesVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{campusServicesVersion: true}); !ok || migration.to != campusServiceContactVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{campusServiceContactVersion: true}); !ok || migration.to != campusMaterialsVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{campusMaterialsVersion: true}); !ok || migration.to != campusServiceOfferPlansVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{campusServiceOfferPlansVersion: true}); !ok || migration.to != campusServiceSecondaryContactVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
	if migration, ok := nextAutoSafeMigration(map[string]bool{campusServiceSecondaryContactVersion: true}); !ok || migration.to != mentorDirectoryVersion {
		t.Fatalf("migration=%#v ok=%v", migration, ok)
	}
}

func TestAutoSafeMigrationRegistryIsContiguous(t *testing.T) {
	current := BaselineVersion
	for _, migration := range autoSafeMigrations {
		if migration.from != current {
			t.Fatalf("migration from %s, want contiguous from %s", migration.from, current)
		}
		if migration.to == "" || migration.apply == nil {
			t.Fatalf("incomplete migration %#v", migration)
		}
		current = migration.to
	}
	if current != Version {
		t.Fatalf("safe migration chain ends at %s, want %s", current, Version)
	}
}

func TestRunDoesNotRecordVersionAfterDDLFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT GET_LOCK").WithArgs(lockName).WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	mock.ExpectExec(regexp.QuoteMeta(createTables[0])).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM schema_migrations WHERE version=?")).WithArgs(Version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta(createTables[0])).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(createTables[1])).WillReturnError(errors.New("ddl failed"))
	mock.ExpectExec("SELECT RELEASE_LOCK").WithArgs(lockName).WillReturnResult(sqlmock.NewResult(0, 0))

	versions, err := Run(context.Background(), db, nil)
	if err == nil || len(versions) != 0 || !strings.Contains(err.Error(), "建表失败") {
		t.Fatalf("versions=%#v err=%v", versions, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
