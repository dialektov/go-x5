package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCountLines(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.txt")
	second := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(first, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("only\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	results := CountLines([]string{second, first, filepath.Join(dir, "missing.txt")}, 0)
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}

	byPath := map[string]Result{}
	for _, item := range results {
		byPath[item.Path] = item
	}
	if byPath[first].Lines != 3 || byPath[first].Err != nil {
		t.Fatalf("first file: %+v", byPath[first])
	}
	if byPath[second].Lines != 1 || byPath[second].Err != nil {
		t.Fatalf("second file: %+v", byPath[second])
	}
	if byPath[filepath.Join(dir, "missing.txt")].Err == nil {
		t.Fatal("missing file did not return an error")
	}
}

func TestCountLinesEmpty(t *testing.T) {
	results := CountLines(nil, 4)
	if len(results) != 0 {
		t.Fatalf("results = %d, want 0", len(results))
	}
}

func TestCountLinesSingleWorker(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	results := CountLines([]string{path}, 1)
	if len(results) != 1 || results[0].Lines != 0 || results[0].Err != nil {
		t.Fatalf("result = %+v", results)
	}
}
