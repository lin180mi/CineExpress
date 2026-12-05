package strmscrape

import "testing"

func TestCatalogWorkSelectsOnlyPrimaryWithinCatalog(t *testing.T) {
	t.Setenv("LITEPAN_CATALOG_FOLDER", "Catalog")
	entries := []strmEntry{
		{absPath: "/media/Catalog/ABC-123/ABC-123-EP.strm"},
		{absPath: "/media/Catalog/ABC-123/ABC-123-HD.strm"},
		{absPath: "/media/Catalog/ABC-123/ABC-1230.strm"},
		{absPath: "/media/Catalog/ABC-123/ad.strm"},
	}
	g := workGroup{relKey: "Catalog/ABC-123", entries: entries}
	code, primary, scoped := catalogWork(g)
	if code != "ABC-123" || primary != "/media/Catalog/ABC-123/ABC-123-HD" || !scoped {
		t.Fatalf("unexpected catalog match: %q %q %v", code, primary, scoped)
	}
	g.relKey = "电影/ABC-123"
	if _, _, scoped := catalogWork(g); scoped {
		t.Fatal("regular media should remain on the TMDB path")
	}
	g.relKey = "Catalog/ABC-123"
	g.entries = append(g.entries, strmEntry{absPath: "/media/Catalog/ABC-123/ABC-123-4K.strm"})
	if _, primary, scoped := catalogWork(g); primary != "" || !scoped {
		t.Fatal("ambiguous primary should not be scraped")
	}
	t.Setenv("LITEPAN_CATALOG_FOLDER", "")
	if _, _, scoped := catalogWork(g); scoped {
		t.Fatal("disabled catalog folder should not match")
	}
}
