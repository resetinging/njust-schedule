package coursecategory

import "testing"

func TestLoadCatalog(t *testing.T) {
	catalog := Load()
	if catalog == nil {
		t.Fatal("catalog is nil")
	}
	if catalog.Version != CatalogVersion {
		t.Fatalf("version=%q", catalog.Version)
	}
	if catalog.Count < 700 {
		t.Fatalf("catalog rows=%d, want at least 700", catalog.Count)
	}
	if len(catalog.ByCode) == 0 || len(catalog.ByName) == 0 {
		t.Fatalf("catalog indexes are empty: code=%d name=%d", len(catalog.ByCode), len(catalog.ByName))
	}
}

func TestNormalizeName(t *testing.T) {
	got := NormalizeName(" 高等数学（Ⅰ） 【上】 ")
	want := "高等数学(i)[上]"
	if got != want {
		t.Fatalf("NormalizeName()=%q, want %q", got, want)
	}
}

func TestParseCatalogDropsAmbiguousIndexes(t *testing.T) {
	catalog := parseCatalog([]byte(`[
		{"course_code":"A1","course_name":"课程","category":"自然科技类"},
		{"course_code":"A1","course_name":"课程","category":"人文素养类"}
	]`))
	if _, ok := catalog.ByCode["A1"]; ok {
		t.Fatal("ambiguous course code must not be indexed")
	}
	if _, ok := catalog.ByName[NormalizeName("课程")]; ok {
		t.Fatal("ambiguous course name must not be indexed")
	}
}
