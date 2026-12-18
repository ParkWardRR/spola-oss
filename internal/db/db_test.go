package db

import (
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestNew(t *testing.T) {
	openTestDB(t)
}

func TestCreateAndGetLink(t *testing.T) {
	d := openTestDB(t)

	link, err := d.CreateLink("test-slug", "https://example.com", 302)
	if err != nil {
		t.Fatal(err)
	}
	if link.Slug != "test-slug" {
		t.Errorf("Slug = %q, want %q", link.Slug, "test-slug")
	}
	if link.Target != "https://example.com" {
		t.Errorf("Target = %q, want %q", link.Target, "https://example.com")
	}

	got, err := d.GetLink("test-slug")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("GetLink returned nil")
	}
	if got.Target != "https://example.com" {
		t.Errorf("GetLink Target = %q, want %q", got.Target, "https://example.com")
	}
}

func TestListLinks(t *testing.T) {
	d := openTestDB(t)
	d.CreateLink("a", "https://a.com", 302)
	d.CreateLink("b", "https://b.com", 301)

	links, err := d.ListLinks()
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 2 {
		t.Errorf("ListLinks returned %d links, want 2", len(links))
	}
}

func TestUpdateLink(t *testing.T) {
	d := openTestDB(t)
	d.CreateLink("upd", "https://old.com", 302)

	link, err := d.UpdateLink("upd", "https://new.com", 301)
	if err != nil {
		t.Fatal(err)
	}
	if link == nil {
		t.Fatal("UpdateLink returned nil")
	}
	if link.Target != "https://new.com" {
		t.Errorf("Target = %q, want %q", link.Target, "https://new.com")
	}
	if link.Status != 301 {
		t.Errorf("Status = %d, want 301", link.Status)
	}
}

func TestDeleteLink(t *testing.T) {
	d := openTestDB(t)
	d.CreateLink("del", "https://del.com", 302)

	deleted, err := d.DeleteLink("del")
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Error("DeleteLink returned false")
	}

	got, err := d.GetLink("del")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Error("GetLink after delete returned non-nil")
	}
}

func TestSlugExists(t *testing.T) {
	d := openTestDB(t)
	d.CreateLink("exists", "https://exists.com", 302)

	yes, err := d.SlugExists("exists")
	if err != nil {
		t.Fatal(err)
	}
	if !yes {
		t.Error("SlugExists(exists) = false, want true")
	}

	no, err := d.SlugExists("nope")
	if err != nil {
		t.Fatal(err)
	}
	if no {
		t.Error("SlugExists(nope) = true, want false")
	}
}

func TestAudit(t *testing.T) {
	d := openTestDB(t)
	d.Audit("admin", "link.create", "test", map[string]string{"target": "https://example.com"})

	var count int
	err := d.read.QueryRow("SELECT COUNT(*) FROM audit").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("audit row count = %d, want 1", count)
	}
}
