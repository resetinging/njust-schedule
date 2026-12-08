package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/resetinging/njust-schedule/internal/store"
)

func TestCampusMaterialsSearchByNameAndCollege(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM campus_materials").
		WithArgs("%数字%", "自动化学院").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id,name,COALESCE\\(description").
		WithArgs("%数字%", "自动化学院", 30, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "price_cents", "original_price_cents",
			"discount_price_cents", "enabled", "sort_order",
		}).AddRow("mat-dsp", "数字信号处理", "自动化学院复习资料", 500, 600, 500, 1, 0))
	mock.ExpectQuery("SELECT material_id,tag_type,tag_value").
		WithArgs("mat-dsp").
		WillReturnRows(sqlmock.NewRows([]string{"material_id", "tag_type", "tag_value"}).
			AddRow("mat-dsp", "college", "自动化学院").
			AddRow("mat-dsp", "major", "电子信息类"))

	server := &Server{store: store.New(db)}
	recorder := httptest.NewRecorder()
	query := url.Values{
		"q":        {"数字"},
		"colleges": {`["自动化学院"]`},
	}
	request := httptest.NewRequest(http.MethodGet, "/api/campus-materials?"+query.Encode(), nil)
	server.campusMaterials(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Success   bool `json:"success"`
		Materials []struct {
			Name               string   `json:"name"`
			PriceCents         int      `json:"price_cents"`
			OriginalPriceCents int      `json:"original_price_cents"`
			DiscountPriceCents int      `json:"discount_price_cents"`
			CollegeTags        []string `json:"college_tags"`
			MajorTags          []string `json:"major_tags"`
		} `json:"materials"`
	}
	if err = json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || len(payload.Materials) != 1 {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	item := payload.Materials[0]
	if item.Name != "数字信号处理" || item.PriceCents != 500 ||
		item.OriginalPriceCents != 600 || item.DiscountPriceCents != 500 ||
		len(item.CollegeTags) != 1 || len(item.MajorTags) != 1 {
		t.Fatalf("unexpected material: %#v", item)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
