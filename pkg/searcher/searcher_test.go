package searcher

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"github.com/startvibecoding/go-ripgrep/pkg/matcher"
	"os"
	"path/filepath"
	"testing"
)

func TestSearcherBasic(t *testing.T) {
	m, err := matcher.BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	content := []byte("hello\nworld\nfoo\nworld bar\n")
	s := NewSearcher(m, 0, 0, 0, false)

	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if res.Stats.Matches != 2 {
		t.Errorf("expected 2 matches, got %d", res.Stats.Matches)
	}
	if len(res.Matches) != 2 {
		t.Fatalf("expected 2 match items, got %d", len(res.Matches))
	}

	if res.Matches[0].Line != "world" || res.Matches[0].LineNum != 2 {
		t.Errorf("unexpected match: %+v", res.Matches[0])
	}
	if res.Matches[1].Line != "world bar" || res.Matches[1].LineNum != 4 {
		t.Errorf("unexpected match: %+v", res.Matches[1])
	}
}

func TestSearcherContext(t *testing.T) {
	m, err := matcher.BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Line 1: hello
	// Line 2: world (match)
	// Line 3: foo
	// Line 4: bar
	content := []byte("hello\nworld\nfoo\nbar\n")
	s := NewSearcher(m, 1, 1, 0, false)

	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	// Expected:
	// Line 1 (context)
	// Line 2 (match)
	// Line 3 (context)
	if len(res.Matches) != 3 {
		t.Fatalf("expected 3 items, got %d", len(res.Matches))
	}

	if !res.Matches[0].IsContext || res.Matches[0].LineNum != 1 || res.Matches[0].Line != "hello" {
		t.Errorf("expected line 1 context, got %+v", res.Matches[0])
	}
	if res.Matches[1].IsContext || res.Matches[1].LineNum != 2 || res.Matches[1].Line != "world" {
		t.Errorf("expected line 2 match, got %+v", res.Matches[1])
	}
	if !res.Matches[2].IsContext || res.Matches[2].LineNum != 3 || res.Matches[2].Line != "foo" {
		t.Errorf("expected line 3 context, got %+v", res.Matches[2])
	}
}

func TestSearcherInvertMatch(t *testing.T) {
	m, err := matcher.BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	content := []byte("hello\nworld\nfoo\n")
	s := NewSearcher(m, 0, 0, 0, true)

	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if res.Stats.Matches != 2 {
		t.Errorf("expected 2 matches, got %d", res.Stats.Matches)
	}
}

func TestSearcherCancellation(t *testing.T) {
	m, err := matcher.BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := NewSearcher(m, 0, 0, 0, false)
	s.SetContext(ctx)

	if _, err := s.SearchReader(bytes.NewReader([]byte("hello\nworld\n")), "test.txt"); err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
}

func TestSearcherReplace(t *testing.T) {
	m, err := matcher.BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	content := []byte("hello world\nfoo bar\n")
	s := NewSearcher(m, 0, 0, 0, false)
	s.SetReplace("earth")

	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if len(res.Matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(res.Matches))
	}

	if res.Matches[0].Line != "hello earth" {
		t.Errorf("expected 'hello earth', got %q", res.Matches[0].Line)
	}

	if len(res.Matches[0].Submatches) != 1 {
		t.Fatalf("expected 1 submatch, got %d", len(res.Matches[0].Submatches))
	}

	if res.Matches[0].Submatches[0].Text != "earth" {
		t.Errorf("expected submatch text 'earth', got %q", res.Matches[0].Submatches[0].Text)
	}
}

func TestSearcherBinaryDetection(t *testing.T) {
	m, err := matcher.BuildMatcher("hello", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Content with a NUL byte in the first 1024 bytes
	content := make([]byte, 100)
	copy(content, "hello\x00world\n")

	s := NewSearcher(m, 0, 0, 0, false)
	res, err := s.SearchReader(bytes.NewReader(content), "binary.bin")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if res.Stats.Matches != 0 {
		t.Errorf("expected 0 matches for binary file, got %d", res.Stats.Matches)
	}
	if len(res.Matches) != 0 {
		t.Errorf("expected 0 match items for binary file, got %d", len(res.Matches))
	}
}

func TestSearcherMaxLineLength(t *testing.T) {
	m, err := matcher.BuildMatcher("hello", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	longLine := append([]byte("hello"), bytes.Repeat([]byte("a"), maxLineLength+1)...)
	content := append(longLine, '\n')
	content = append(content, []byte("hello world\n")...)

	s := NewSearcher(m, 0, 0, 0, false)
	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if res.Stats.Matches != 2 {
		t.Errorf("expected 2 matches, got %d", res.Stats.Matches)
	}
	if len(res.Matches) != 2 {
		t.Fatalf("expected 2 match items, got %d", len(res.Matches))
	}
	if len(res.Matches[0].Line) != maxLineLength {
		t.Errorf("expected first long line to be truncated to %d bytes, got %d", maxLineLength, len(res.Matches[0].Line))
	}
}

func TestSearcherMaxCount(t *testing.T) {
	m, err := matcher.BuildMatcher("match", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	content := []byte("match line 1\nmatch line 2\nmatch line 3\nno match\n")
	s := NewSearcher(m, 0, 0, 2, false)

	res, err := s.SearchReader(bytes.NewReader(content), "test.txt")
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if res.Stats.Matches != 2 {
		t.Errorf("expected 2 matches (max-count), got %d", res.Stats.Matches)
	}
}

func TestSearcherMaxCountIncludesAfterContext(t *testing.T) {
	m, err := matcher.BuildMatcher("a", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := NewSearcher(m, 0, 2, 1, false)
	res, err := s.SearchReader(bytes.NewReader([]byte("a\na\nb\nc\n")), "test.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Stats.Matches, 1; got != want {
		t.Fatalf("expected %d match, got %d", want, got)
	}
	if got, want := len(res.Matches), 3; got != want {
		t.Fatalf("expected %d result lines, got %d", want, got)
	}
	if !res.Matches[1].IsContext || res.Matches[1].Line != "a" {
		t.Fatalf("expected second matching line to be context after max-count: %+v", res.Matches[1])
	}
	if !res.Matches[2].IsContext || res.Matches[2].Line != "b" {
		t.Fatalf("expected trailing after-context: %+v", res.Matches[2])
	}
}

func TestSearcherPreservesJSONLineMetadata(t *testing.T) {
	m, err := matcher.BuildMatcher("match", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := NewSearcher(m, 0, 0, 0, false)
	res, err := s.SearchReader(bytes.NewReader([]byte("match match\r\nmatch")), "test.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Stats.MatchOccurrences, 3; got != want {
		t.Fatalf("expected %d match occurrences, got %d", want, got)
	}
	if got, want := res.Matches[0].LineEnding, "\r\n"; got != want {
		t.Fatalf("expected line ending %q, got %q", want, got)
	}
	if got, want := res.Matches[1].LineEnding, ""; got != want {
		t.Fatalf("expected no line ending, got %q", got)
	}
	if got, want := res.Matches[1].Offset, len("match match\r\n"); got != want {
		t.Fatalf("expected offset %d, got %d", want, got)
	}
	if got, want := res.Stats.BytesSearched, int64(len("match match\r\nmatch")); got != want {
		t.Fatalf("expected %d searched bytes, got %d", want, got)
	}
}

func TestSearchFileZipReturnsEntryErrorsAndPartialResults(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	good, err := zw.Create("good.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := good.Write([]byte("needle\n")); err != nil {
		t.Fatal(err)
	}
	bad, err := zw.Create("bad.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.Write([]byte("bad\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	// Change the second entry to an unsupported compression method. The zip
	// directory remains readable, but opening that entry must report an error.
	data := buf.Bytes()
	localSig := []byte{'P', 'K', 3, 4}
	firstLocal := bytes.Index(data, localSig)
	secondLocalRel := bytes.Index(data[firstLocal+4:], localSig)
	if firstLocal < 0 || secondLocalRel < 0 {
		t.Fatal("could not locate second local header")
	}
	secondLocal := firstLocal + 4 + secondLocalRel
	binary.LittleEndian.PutUint16(data[secondLocal+8:secondLocal+10], 99)

	centralSig := []byte{'P', 'K', 1, 2}
	firstCentral := bytes.Index(data, centralSig)
	secondCentralRel := bytes.Index(data[firstCentral+4:], centralSig)
	if firstCentral < 0 || secondCentralRel < 0 {
		t.Fatal("could not locate second central header")
	}
	secondCentral := firstCentral + 4 + secondCentralRel
	binary.LittleEndian.PutUint16(data[secondCentral+10:secondCentral+12], 99)

	path := filepath.Join(t.TempDir(), "test.zip")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	m, err := matcher.BuildMatcher("needle", true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSearcher(m, 0, 0, 0, false)
	s.SetSearchZip(true)
	results, err := s.SearchFile(path)
	if err == nil {
		t.Fatal("expected unsupported ZIP entry to return an error")
	}
	if len(results) != 1 || results[0].Path != path+"//good.txt" {
		t.Fatalf("expected the valid ZIP entry to be preserved, got %+v", results)
	}
}
