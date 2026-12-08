package store

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/resetinging/njust-schedule/internal/campus"
)

func TestPublicCampusServicesFiltersAndPaginates(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM campus_services")).
		WithArgs("2026-11-24", "2026-11-24", campus.CategoryGraduate, campus.CampusAll, campus.CampusJiangyin).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id,COALESCE").
		WithArgs("2026-11-24", "2026-11-24", campus.CategoryGraduate, campus.CampusAll, campus.CampusJiangyin, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "category", "provider_name", "title", "summary", "details", "audience",
			"price_label", "campus_scope", "qualification_note", "contact_type",
			"contact_value", "contact_note", "secondary_contact_type",
			"secondary_contact_value", "sponsored", "verified", "enabled",
			"priority", "start_at", "end_at", "offer_plans",
		}).AddRow(
			"campus-1", campus.CategoryGraduate, "机构", "保研咨询", "摘要", "",
			"大三学生", "按次", campus.CampusJiangyin, "已审核",
			campus.ContactWeChat, "njust_service", "添加请注明校园服务",
			"", "", true, true, true, 10, "2026-11-01", "2026-12-31", "[]",
		))

	items, total, err := New(db).PublicCampusServices(
		context.Background(), campus.CategoryGraduate, campus.CampusJiangyin,
		"2026-11-24", 0, 20,
	)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != "campus-1" || !items[0].Verified {
		t.Fatalf("items=%+v total=%d", items, total)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicCampusServicesConsultationCombinesExamAndGraduate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const today = "2026-12-09"
	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT COUNT(*) FROM campus_services WHERE enabled=1 AND verified=1 AND contact_value<>'' AND start_at<=? AND (end_at IS NULL OR end_at>=?) AND category IN (?,?)",
	)).
		WithArgs(today, today, campus.CategoryExam, campus.CategoryGraduate).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT "+campusServiceColumns+" FROM campus_services WHERE enabled=1 AND verified=1 AND contact_value<>'' AND start_at<=? AND (end_at IS NULL OR end_at>=?) AND category IN (?,?) ORDER BY priority DESC,start_at DESC,id LIMIT ? OFFSET ?",
	)).
		WithArgs(today, today, campus.CategoryExam, campus.CategoryGraduate, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	items, total, err := New(db).PublicCampusServices(
		context.Background(), campus.CategoryConsultation, "", today, 0, 20,
	)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(items) != 0 {
		t.Fatalf("items=%+v total=%d", items, total)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateCampusServiceLeadHandlesDuplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	input := CampusServiceLeadInput{
		ServiceID: "campus-1", StudentKey: "student", ContactType: campus.ContactPhone,
		ContactCiphertext: "cipher", ContactMask: "138****8000", DedupeKey: "dedupe",
		ConsentVersion: campus.ConsentVersion, RetentionDays: 30,
	}
	mock.ExpectExec("INSERT INTO campus_service_leads").
		WithArgs(
			input.ServiceID, input.StudentKey, input.ContactType, input.ContactCiphertext,
			input.ContactMask, input.DedupeKey, input.Note, input.ConsentVersion,
			input.RetentionDays,
		).
		WillReturnResult(sqlmock.NewResult(0, 0))
	id, inserted, err := New(db).CreateCampusServiceLead(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if id != 0 || inserted {
		t.Fatalf("id=%d inserted=%v", id, inserted)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPurgeExpiredCampusServiceLeads(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectExec("DELETE FROM campus_service_leads WHERE expires_at").
		WillReturnResult(sqlmock.NewResult(0, 3))
	removed, err := New(db).PurgeExpiredCampusServiceLeads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if removed != 3 {
		t.Fatalf("removed=%d", removed)
	}
}

func TestUpdateCampusServiceLeadStatusTreatsUnchangedRowAsSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectExec("UPDATE campus_service_leads SET status").
		WithArgs("new", "", int64(9)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT id FROM campus_service_leads WHERE id=?").
		WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	ok, err := New(db).UpdateCampusServiceLeadStatus(context.Background(), 9, "new", "")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestReplaceCampusServicesUpsertsAndPrunes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	item := campus.Service{
		ID: "campus-1", Category: campus.CategoryOperator, ProviderName: "机构",
		Title: "咨询", Summary: "摘要", Audience: "在校生", PriceLabel: "面议",
		CampusScope: campus.CampusAll, Sponsored: true, Verified: true, Enabled: true,
		ContactType: campus.ContactQQ, ContactValue: "12345678", ContactNote: "添加请注明",
		SecondaryContactType: campus.ContactWeChat, SecondaryContactValue: "njust_service",
		Priority: 10, StartDate: "2026-11-24",
		OfferPlans: []campus.OfferPlan{{
			Title: "40套餐", DataLabel: "80G 全国流量",
			BroadbandLabel: "宿舍宽带", Benefits: []string{"送100话费"},
		}},
	}
	mock.ExpectBegin()
	prepared := mock.ExpectPrepare("INSERT INTO campus_services")
	prepared.ExpectExec().WithArgs(
		item.ID, item.Category, item.ProviderName, item.Title, item.Summary,
		item.Details, item.Audience, item.PriceLabel, item.CampusScope,
		item.QualificationNote, item.ContactType, item.ContactValue, item.ContactNote,
		item.SecondaryContactType, item.SecondaryContactValue,
		item.Sponsored, item.Verified, item.Enabled, item.Priority,
		item.StartDate, item.EndDate,
		`[{"title":"40套餐","data_label":"80G 全国流量","broadband_label":"宿舍宽带","benefits":["送100话费"]}]`,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("DELETE FROM campus_services WHERE id NOT IN").
		WithArgs(item.ID).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	if err = New(db).ReplaceCampusServices(context.Background(), []campus.Service{item}); err != nil {
		t.Fatal(err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
