package printer

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// Submatch represents a matched portion of a line.
type Submatch struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

// SearchMatch represents a single matched line or context line.
type SearchMatch struct {
	Line       string     `json:"line"`
	LineNum    int        `json:"line_number"`
	IsContext  bool       `json:"is_context"`
	Submatches []Submatch `json:"submatches"`

	// LineEnding and Offset preserve information needed by ripgrep's JSON
	// format without changing the line-oriented text output.
	LineEnding string `json:"-"`
	Offset     int    `json:"-"`
}

// FileStats holds stats for a searched file.
type FileStats struct {
	SearchedLines    int   `json:"searched_lines"`
	Matches          int   `json:"matches"`
	MatchOccurrences int   `json:"match_occurrences"`
	BytesSearched    int64 `json:"bytes_searched"`
}

// FileResult represents the complete search results for one file.
type FileResult struct {
	Path    string        `json:"path"`
	Matches []SearchMatch `json:"matches"`
	Stats   FileStats     `json:"stats"`
	Elapsed time.Duration `json:"elapsed"`
}

// Config controls printer options.
type Config struct {
	Group         bool // Group matches by filename
	Color         bool // Enable ANSI colors
	JSON          bool // Output NDJSON format
	WithLineNum   bool // Show line numbers
	WithFilename  bool // Show filenames
	WithColumnNum bool // Show column number of first match
	OnlyMatching  bool // Show only matching parts of line
	Count         bool // Show only match count per file
}

// Printer formats and outputs search results.
type Printer struct {
	cfg Config
	w   io.Writer
}

// NewPrinter creates a new Printer.
func NewPrinter(w io.Writer, cfg Config) *Printer {
	return &Printer{cfg: cfg, w: w}
}

// PrintFileResult prints the search result of a single file.
func (p *Printer) PrintFileResult(res FileResult) error {
	if p.cfg.JSON {
		return p.printJSON(res)
	}

	if len(res.Matches) == 0 && (!p.cfg.Count || res.Stats.Matches == 0) {
		return nil
	}

	if p.cfg.Count {
		var err error
		if p.cfg.WithFilename {
			if p.cfg.Color {
				_, err = fmt.Fprintf(p.w, "\x1b[35m%s\x1b[0m:%d\n", res.Path, res.Stats.Matches)
			} else {
				_, err = fmt.Fprintf(p.w, "%s:%d\n", res.Path, res.Stats.Matches)
			}
		} else {
			_, err = fmt.Fprintf(p.w, "%d\n", res.Stats.Matches)
		}
		return err
	}

	if p.cfg.Group {
		// Grouped style:
		// path/to/file
		// 10:match
		// 11-context
		if p.cfg.WithFilename {
			var err error
			if p.cfg.Color {
				_, err = fmt.Fprintf(p.w, "\x1b[35m%s\x1b[0m\n", res.Path)
			} else {
				_, err = fmt.Fprintf(p.w, "%s\n", res.Path)
			}
			if err != nil {
				return err
			}
		}

		for _, m := range res.Matches {
			if err := p.printLine(res.Path, m, false); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(p.w); err != nil { // Empty line between files
			return err
		}
	} else {
		// Non-grouped style:
		// path/to/file:10:match
		for _, m := range res.Matches {
			if err := p.printLine(res.Path, m, true); err != nil {
				return err
			}
		}
	}

	return nil
}

func (p *Printer) printLine(path string, m SearchMatch, printPath bool) error {
	if p.cfg.OnlyMatching && len(m.Submatches) > 0 && !m.IsContext {
		for _, sub := range m.Submatches {
			var sb strings.Builder
			if printPath && p.cfg.WithFilename {
				if p.cfg.Color {
					sb.WriteString(fmt.Sprintf("\x1b[35m%s\x1b[0m:", path))
				} else {
					sb.WriteString(path + ":")
				}
			}
			if p.cfg.WithLineNum {
				lineNumStr := fmt.Sprintf("%d", m.LineNum)
				if p.cfg.Color {
					sb.WriteString(fmt.Sprintf("\x1b[32m%s\x1b[0m:", lineNumStr))
				} else {
					sb.WriteString(lineNumStr + ":")
				}
			}
			if p.cfg.WithColumnNum {
				colStr := fmt.Sprintf("%d", sub.Start+1)
				sb.WriteString(colStr + ":")
			}
			if p.cfg.Color {
				sb.WriteString(fmt.Sprintf("\x1b[1;31m%s\x1b[0m", sub.Text))
			} else {
				sb.WriteString(sub.Text)
			}
			if _, err := fmt.Fprintln(p.w, sb.String()); err != nil {
				return err
			}
		}
		return nil
	}

	var sb strings.Builder

	if printPath && p.cfg.WithFilename {
		if p.cfg.Color {
			sb.WriteString(fmt.Sprintf("\x1b[35m%s\x1b[0m", path))
		} else {
			sb.WriteString(path)
		}
		if m.IsContext {
			sb.WriteRune('-')
		} else {
			sb.WriteRune(':')
		}
	}

	if p.cfg.WithLineNum {
		lineNumStr := fmt.Sprintf("%d", m.LineNum)
		if p.cfg.Color {
			sb.WriteString(fmt.Sprintf("\x1b[32m%s\x1b[0m", lineNumStr))
		} else {
			sb.WriteString(lineNumStr)
		}
		if m.IsContext {
			sb.WriteRune('-')
		} else {
			sb.WriteRune(':')
		}
	}

	if p.cfg.WithColumnNum && len(m.Submatches) > 0 && !m.IsContext {
		colStr := fmt.Sprintf("%d", m.Submatches[0].Start+1)
		sb.WriteString(colStr)
		sb.WriteRune(':')
	}

	// Print match line text with coloring if active
	if p.cfg.Color && len(m.Submatches) > 0 && !m.IsContext {
		// Highlight matched spans in red and bold
		lastIdx := 0
		lineBytes := []byte(m.Line)
		for _, sub := range m.Submatches {
			if sub.Start >= lastIdx && sub.End <= len(lineBytes) {
				sb.Write(lineBytes[lastIdx:sub.Start])
				sb.WriteString("\x1b[1;31m")
				sb.Write(lineBytes[sub.Start:sub.End])
				sb.WriteString("\x1b[0m")
				lastIdx = sub.End
			}
		}
		if lastIdx < len(lineBytes) {
			sb.Write(lineBytes[lastIdx:])
		}
	} else {
		sb.WriteString(m.Line)
	}

	// Strip trailing newline if any, and print
	lineOut := strings.TrimRight(sb.String(), "\r\n")
	_, err := fmt.Fprintln(p.w, lineOut)
	return err
}

// Ripgrep JSON types
type jsonMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type jsonDataText struct {
	Text string `json:"text"`
}

func (t jsonDataText) MarshalJSON() ([]byte, error) {
	if utf8.ValidString(t.Text) {
		return json.Marshal(struct {
			Text string `json:"text"`
		}{Text: t.Text})
	}
	return json.Marshal(struct {
		Bytes string `json:"bytes"`
	}{Bytes: base64.StdEncoding.EncodeToString([]byte(t.Text))})
}

type jsonBeginData struct {
	Path jsonDataText `json:"path"`
}

type jsonMatchData struct {
	Path           jsonDataText   `json:"path"`
	Lines          jsonDataText   `json:"lines"`
	LineNumber     int            `json:"line_number"`
	AbsoluteOffset int            `json:"absolute_offset"`
	Submatches     []jsonSubmatch `json:"submatches"`
}

type jsonSubmatch struct {
	Match jsonDataText `json:"match"`
	Start int          `json:"start"`
	End   int          `json:"end"`
}

type jsonElapsed struct {
	Secs  int64  `json:"secs"`
	Nanos int64  `json:"nanos"`
	Human string `json:"human"`
}

func makeJSONElapsed(elapsed time.Duration) jsonElapsed {
	return jsonElapsed{
		Secs:  int64(elapsed / time.Second),
		Nanos: int64(elapsed % time.Second),
		Human: fmt.Sprintf("%.6fs", elapsed.Seconds()),
	}
}

type jsonEndStats struct {
	Elapsed           jsonElapsed `json:"elapsed"`
	Searches          int         `json:"searches"`
	SearchesWithMatch int         `json:"searches_with_match"`
	BytesSearched     int64       `json:"bytes_searched"`
	BytesPrinted      int64       `json:"bytes_printed"`
	MatchedLines      int         `json:"matched_lines"`
	Matches           int         `json:"matches"`
}

type jsonEndData struct {
	Path         jsonDataText `json:"path"`
	BinaryOffset *int         `json:"binary_offset"`
	Stats        jsonEndStats `json:"stats"`
}

func (p *Printer) printJSON(res FileResult) error {
	enc := json.NewEncoder(p.w)

	// 1. Emit "begin" message
	begin := jsonMessage{
		Type: "begin",
		Data: jsonBeginData{
			Path: jsonDataText{Text: res.Path},
		},
	}
	if err := enc.Encode(begin); err != nil {
		return err
	}

	// 2. Emit "match" or "context" messages
	for _, m := range res.Matches {
		lineText := m.Line + m.LineEnding
		if m.IsContext {
			contextMsg := jsonMessage{
				Type: "context",
				Data: jsonMatchData{
					Path:           jsonDataText{Text: res.Path},
					Lines:          jsonDataText{Text: lineText},
					LineNumber:     m.LineNum,
					AbsoluteOffset: m.Offset,
					Submatches:     []jsonSubmatch{},
				},
			}
			if err := enc.Encode(contextMsg); err != nil {
				return err
			}
		} else {
			submatches := make([]jsonSubmatch, len(m.Submatches))
			for i, sub := range m.Submatches {
				submatches[i] = jsonSubmatch{
					Match: jsonDataText{Text: sub.Text},
					Start: sub.Start,
					End:   sub.End,
				}
			}

			matchMsg := jsonMessage{
				Type: "match",
				Data: jsonMatchData{
					Path:           jsonDataText{Text: res.Path},
					Lines:          jsonDataText{Text: lineText},
					LineNumber:     m.LineNum,
					AbsoluteOffset: m.Offset,
					Submatches:     submatches,
				},
			}
			if err := enc.Encode(matchMsg); err != nil {
				return err
			}
		}
	}

	// 3. Emit "end" message
	matchOccurrences := res.Stats.MatchOccurrences
	if matchOccurrences == 0 && res.Stats.Matches > 0 {
		// Preserve useful output for FileResults constructed by SDK callers
		// that predate MatchOccurrences.
		matchOccurrences = res.Stats.Matches
	}
	searchesWithMatch := 0
	if res.Stats.Matches > 0 {
		searchesWithMatch = 1
	}
	end := jsonMessage{
		Type: "end",
		Data: jsonEndData{
			Path:         jsonDataText{Text: res.Path},
			BinaryOffset: nil,
			Stats: jsonEndStats{
				Elapsed:           makeJSONElapsed(res.Elapsed),
				Searches:          1,
				SearchesWithMatch: searchesWithMatch,
				BytesSearched:     res.Stats.BytesSearched,
				BytesPrinted:      0,
				MatchedLines:      res.Stats.Matches,
				Matches:           matchOccurrences,
			},
		},
	}
	return enc.Encode(end)
}

// PrintSummary prints overall execution summary in JSON or CLI format if required.
func (p *Printer) PrintSummary(totalFiles, totalMatches, totalLines int, elapsed time.Duration) error {
	// Retain the original API. New callers that track exact statistics should
	// use PrintSummaryStats.
	_ = totalLines
	return p.PrintSummaryStats(totalFiles, totalMatches, totalMatches, 0, elapsed)
}

// PrintSummaryStats prints a summary with separate matched-line and match
// occurrence counts, as required by ripgrep's JSON schema.
func (p *Printer) PrintSummaryStats(totalFiles, matchedLines, matchOccurrences int, bytesSearched int64, elapsed time.Duration) error {
	return p.PrintSearchSummary(totalFiles, totalFiles, matchedLines, matchOccurrences, bytesSearched, elapsed)
}

func (p *Printer) PrintSearchSummary(totalFiles, matchedFiles, matchedLines, matchOccurrences int, bytesSearched int64, elapsed time.Duration) error {
	if !p.cfg.JSON {
		return nil
	}
	type jsonSummaryData struct {
		ElapsedTotal jsonElapsed  `json:"elapsed_total"`
		Stats        jsonEndStats `json:"stats"`
	}
	summary := jsonMessage{
		Type: "summary",
		Data: jsonSummaryData{
			ElapsedTotal: makeJSONElapsed(elapsed),
			Stats: jsonEndStats{
				Elapsed:           makeJSONElapsed(elapsed),
				Searches:          totalFiles,
				SearchesWithMatch: matchedFiles,
				BytesSearched:     bytesSearched,
				BytesPrinted:      0,
				MatchedLines:      matchedLines,
				Matches:           matchOccurrences,
			},
		},
	}
	return json.NewEncoder(p.w).Encode(summary)
}

// IsTerminal returns true if fd is a terminal.
func IsTerminal() bool {
	o, _ := os.Stdout.Stat()
	return (o.Mode() & os.ModeCharDevice) == os.ModeCharDevice
}
