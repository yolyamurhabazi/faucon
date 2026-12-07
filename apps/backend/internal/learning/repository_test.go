package learning

import (
	"strings"
	"testing"
)

func TestNormalizeCatalogQueryAppliesSafePagination(t *testing.T) {
	query := normalizeCatalogQuery(CatalogQuery{Locale: " FR-ca ", Page: -1, PerPage: 500})
	if query.Locale != "fr-ca" || query.Page != 1 || query.PerPage != maximumPageSize {
		t.Fatalf("normalized query = %#v", query)
	}
}

func TestBuildCatalogWhereAlwaysEnforcesPublicVisibility(t *testing.T) {
	where, arguments := buildCatalogWhere(CatalogQuery{
		Locale: "fr", Search: `100%_course`, Category: "digital-skills", Pricing: "free",
	}, []any{"fr"})
	for _, required := range []string{"course.status = 'active'", "NOT course.is_private", "NOT course.only_for_students", "course.price_minor = 0", "WITH RECURSIVE selected_categories", "child.parent_id = parent.id", "child.enabled"} {
		if !strings.Contains(where, required) {
			t.Fatalf("where clause misses %q: %s", required, where)
		}
	}
	if len(arguments) != 3 || arguments[1] != `%100\%\_course%` || arguments[2] != "digital-skills" {
		t.Fatalf("arguments = %#v", arguments)
	}
	if strings.Contains(where, "%!") {
		t.Fatalf("where clause contains a formatting error: %s", where)
	}
}

func TestDecodeChapterItemsReturnsEmptyCollection(t *testing.T) {
	var items []ChapterItem
	if err := decodeChapterItems([]byte(`[]`), &items); err != nil {
		t.Fatal(err)
	}
	if items == nil || len(items) != 0 {
		t.Fatalf("items = %#v", items)
	}
}
