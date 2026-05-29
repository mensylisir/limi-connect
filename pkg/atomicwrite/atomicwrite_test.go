package atomicwrite

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")

	data := []byte("hello atomic world")
	if err := WriteFile(path, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	read, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(read) != string(data) {
		t.Fatalf("expected %q, got %q", data, read)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if info.Mode().Perm() != 0644 {
		t.Fatalf("expected perm 0644, got %o", info.Mode().Perm())
	}
}

func TestWriteJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")

	v := map[string]string{"key": "value"}
	if err := WriteJSON(path, v); err != nil {
		t.Fatalf("write json: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty json file")
	}
}

func TestWriteFile_Overwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overwrite.txt")

	_ = os.WriteFile(path, []byte("old"), 0644)

	data := []byte("new content")
	if err := WriteFile(path, data, 0600); err != nil {
		t.Fatalf("overwrite file: %v", err)
	}

	read, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(read) != string(data) {
		t.Fatalf("expected %q, got %q", data, read)
	}
}
