package coursecategory

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

const CatalogVersion = "xxk-2026-v1"

//go:embed data/xxk-2026.json
var embeddedCatalog []byte

type rawEntry struct {
	CourseCode string `json:"course_code"`
	CourseName string `json:"course_name"`
	Category   string `json:"category"`
}

type Catalog struct {
	Version string            `json:"version"`
	Count   int               `json:"count"`
	ByCode  map[string]string `json:"by_code"`
	ByName  map[string]string `json:"by_name"`
}

var (
	loadOnce sync.Once
	loaded   *Catalog
)

var dateHeaderPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func Load() *Catalog {
	loadOnce.Do(func() {
		loaded = parseCatalog(embeddedCatalog)
	})
	return loaded
}

func parseCatalog(raw []byte) *Catalog {
	catalog := &Catalog{
		Version: CatalogVersion,
		ByCode:  map[string]string{},
		ByName:  map[string]string{},
	}
	var rows []rawEntry
	if err := json.Unmarshal(raw, &rows); err != nil {
		return catalog
	}

	codeCategories := map[string]map[string]bool{}
	nameCategories := map[string]map[string]bool{}
	for _, row := range rows {
		code := strings.TrimSpace(row.CourseCode)
		name := strings.TrimSpace(row.CourseName)
		category := strings.TrimSpace(row.Category)
		if code == "" || name == "" || category == "" ||
			code == "课程号" || name == "课程名" ||
			category == "2026版分类" || category == "备注说明" ||
			dateHeaderPattern.MatchString(code) {
			continue
		}
		addCategory(codeCategories, code, category)
		addCategory(nameCategories, NormalizeName(name), category)
		catalog.Count++
	}

	for code, categories := range codeCategories {
		if len(categories) == 1 {
			for category := range categories {
				catalog.ByCode[code] = category
			}
		}
	}
	for name, categories := range nameCategories {
		if len(categories) == 1 {
			for category := range categories {
				catalog.ByName[name] = category
			}
		}
	}
	return catalog
}

func addCategory(index map[string]map[string]bool, key, category string) {
	if key == "" {
		return
	}
	if index[key] == nil {
		index[key] = map[string]bool{}
	}
	index[key][category] = true
}

func NormalizeName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.NewReplacer(
		"（", "(",
		"）", ")",
		"【", "[",
		"】", "]",
		"Ⅰ", "I",
		"Ⅱ", "II",
		"Ⅲ", "III",
		"Ⅳ", "IV",
		"Ⅴ", "V",
		"Ⅵ", "VI",
		"Ⅶ", "VII",
		"Ⅷ", "VIII",
		"Ⅸ", "IX",
		"Ⅹ", "X",
	).Replace(value)
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		if unicode.IsSpace(r) {
			continue
		}
		builder.WriteRune(unicode.ToLower(r))
	}
	return builder.String()
}
