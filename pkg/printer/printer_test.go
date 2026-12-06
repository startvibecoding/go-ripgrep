package printer

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPrinterGrouped(t *testing.T) {
	var buf bytes.Buffer
	cfg := Config{
		Group:        true,
		Color:        false,
		WithLineNum:  true,
		WithFilename: true,
	}
	p := NewPrinter(&buf, cfg)

	res := FileResult{
		Path: "test.txt",
		Matches: []SearchMatch{
			{
				Line:      "hello world\n",
				LineNum:   1,
				IsContext: false,
				Submatches: []Submatch{
					{Start: 0, End: 5, Text: "hello"},
				},
			},
		},
		Stats: FileStats{SearchedLines: 10, Matches: 1},
	}

	if err := p.PrintFileResult(res); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "test.txt\n1:hello world\n\n"
	if buf.String() != expected {
		t.Errorf("expected output:\n%q\ngot:\n%q", expected, buf.String())
	}
}

func TestPrinterNonGrouped(t *testing.T) {
	var buf bytes.Buffer
	cfg := Config{
		Group:        false,
		Color:        false,
		WithLineNum:  true,
		WithFilename: true,
	}
	p := NewPrinter(&buf, cfg)

	res := FileResult{
		Path: "test.txt",
		Matches: []SearchMatch{
			{
				Line:      "hello world\n",
				LineNum:   1,
				IsContext: false,
				Submatches: []Submatch{
					{Start: 0, End: 5, Text: "hello"},
				},
			},
		},
		Stats: FileStats{SearchedLines: 10, Matches: 1},
	}

	if err := p.PrintFileResult(res); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "test.txt:1:hello world\n"
	if buf.String() != expected {
		t.Errorf("expected output:\n%q\ngot:\n%q", expected, buf.String())
	}
}

func TestPrinterJSON(t *testing.T) {
	var buf bytes.Buffer
	cfg := Config{JSON: true}
	p := NewPrinter(&buf, cfg)

	res := FileResult{
		Path: "test.txt",
		Matches: []SearchMatch{
			{
				Line:      "hello world\n",
				LineNum:   1,
				IsContext: false,
				Submatches: []Submatch{
					{Start: 0, End: 5, Text: "hello"},
				},
			},
		},
		Stats: FileStats{SearchedLines: 10, Matches: 1},
	}

	if err := p.PrintFileResult(res); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON messages (begin, match, end), got %d lines: %v", len(lines), lines)
	}

	// Verify "begin"
	var beginMsg jsonMessage
	if err := json.Unmarshal([]byte(lines[0]), &beginMsg); err != nil {
		t.Fatalf("failed to decode begin: %v", err)
	}
	if beginMsg.Type != "begin" {
		t.Errorf("expected first message type 'begin', got %q", beginMsg.Type)
	}

	// Verify "match"
	var matchMsg jsonMessage
	if err := json.Unmarshal([]byte(lines[1]), &matchMsg); err != nil {
		t.Fatalf("failed to decode match: %v", err)
	}
	if matchMsg.Type != "match" {
		t.Errorf("expected second message type 'match', got %q", matchMsg.Type)
	}

	// Verify "end"
	var endMsg jsonMessage
	if err := json.Unmarshal([]byte(lines[2]), &endMsg); err != nil {
		t.Fatalf("failed to decode end: %v", err)
	}
	if endMsg.Type != "end" {
		t.Errorf("expected third message type 'end', got %q", endMsg.Type)
	}
}

func TestPrinterJSONSchemaMetadata(t *testing.T) {
	var buf bytes.Buffer
	p := NewPrinter(&buf, Config{JSON: true})
	res := FileResult{
		Path: "test.txt",
		Matches: []SearchMatch{{
			Line:       "match match",
			LineEnding: "\n",
			LineNum:    3,
			Offset:     42,
			Submatches: []Submatch{{Start: 0, End: 5, Text: "match"}, {Start: 6, End: 11, Text: "match"}},
		}},
		Stats: FileStats{Matches: 1, MatchOccurrences: 2, BytesSearched: 12},
	}
	if err := p.PrintFileResult(res); err != nil {
		t.Fatal(err)
	}
	output := buf.String()
	for _, want := range []string{
		`"lines":{"text":"match match\n"}`,
		`"absolute_offset":42`,
		`"binary_offset":null`,
		`"matched_lines":1`,
		`"matches":2`,
		`"bytes_searched":12`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("JSON output missing %s:\n%s", want, output)
		}
	}
}

func TestPrinterJSONUsesBase64ForInvalidUTF8(t *testing.T) {
	var buf bytes.Buffer
	p := NewPrinter(&buf, Config{JSON: true})
	res := FileResult{Path: string([]byte{0xff})}
	if err := p.PrintFileResult(res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"path":{"bytes":"/w=="}`) {
		t.Fatalf("expected base64 path, got %s", buf.String())
	}
}

type errorWriter struct {
	err error
}

func (w errorWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestPrinterTextPropagatesWriteErrors(t *testing.T) {
	wantErr := errors.New("write failed")
	p := NewPrinter(errorWriter{err: wantErr}, Config{WithFilename: true})
	res := FileResult{Path: "test.txt", Matches: []SearchMatch{{Line: "match", LineNum: 1}}}
	if err := p.PrintFileResult(res); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}
