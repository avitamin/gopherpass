package domain

import "testing"

func TestItemResourcePathEscapesAndTrimsID(t *testing.T) {
	t.Parallel()

	got := ItemResourcePath(" itm 123/abc ")
	want := "/api/v1/items/itm%20123%2Fabc"
	if got != want {
		t.Fatalf("ItemResourcePath() = %q, want %q", got, want)
	}
}

func TestItemIDFromPath(t *testing.T) {
	t.Parallel()

	itemID, ok := ItemIDFromPath("/api/v1/items/itm_123")
	if !ok {
		t.Fatal("ItemIDFromPath() ok = false, want true")
	}
	if itemID != "itm_123" {
		t.Fatalf("ItemIDFromPath() itemID = %q, want %q", itemID, "itm_123")
	}
}

func TestItemIDFromPathRejectsNestedSegments(t *testing.T) {
	t.Parallel()

	if _, ok := ItemIDFromPath("/api/v1/items/itm_123/extra"); ok {
		t.Fatal("ItemIDFromPath() ok = true, want false")
	}
}

func TestAllowHeaders(t *testing.T) {
	t.Parallel()

	if got := ItemsCollectionAllowHeader(); got != "GET, POST" {
		t.Fatalf("ItemsCollectionAllowHeader() = %q, want %q", got, "GET, POST")
	}
	if got := ItemResourceAllowHeader(); got != "GET, PUT, DELETE" {
		t.Fatalf("ItemResourceAllowHeader() = %q, want %q", got, "GET, PUT, DELETE")
	}
}
