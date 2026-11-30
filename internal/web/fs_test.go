package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFSBrowserAndContainment(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "Vacation")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "photo.jpg"), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("hide"), 0o644); err != nil {
		t.Fatal(err)
	}

	roots := []RootInfo{{Name: "Root", Path: root}}
	if !IsPathAllowed(sub, roots) {
		t.Fatalf("expected %s to be allowed", sub)
	}
	if IsPathAllowed("/etc/passwd", roots) {
		t.Fatalf("expected /etc/passwd to be rejected")
	}

	resp, err := ListDirectory(root, roots, false)
	if err != nil {
		t.Fatalf("ListDirectory: %v", err)
	}
	if len(resp.Entries) != 2 {
		t.Fatalf("expected 2 visible entries, got %d", len(resp.Entries))
	}
	if !resp.Entries[0].IsDir || resp.Entries[0].Name != "Vacation" {
		t.Fatalf("expected directory first, got %+v", resp.Entries[0])
	}
	if !resp.Entries[1].IsMedia || resp.Entries[1].Name != "photo.jpg" {
		t.Fatalf("expected media file second, got %+v", resp.Entries[1])
	}
}
