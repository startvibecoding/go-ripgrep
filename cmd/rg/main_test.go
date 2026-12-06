package main

import (
	"reflect"
	"testing"
)

func TestParseArgsOverrides(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected *CliArgs
	}{
		{
			name: "case-sensitivity override: -i -s",
			args: []string{"-i", "-s", "pattern"},
			expected: &CliArgs{
				Pattern:         "pattern",
				Color:           "auto",
				CaseInsensitive: false,
				LineNumber:      false,
			},
		},
		{
			name: "case-sensitivity override: -s -i",
			args: []string{"-s", "-i", "pattern"},
			expected: &CliArgs{
				Pattern:         "pattern",
				Color:           "auto",
				CaseInsensitive: true,
				LineNumber:      false,
			},
		},
		{
			name: "line-number override: -n -N",
			args: []string{"-n", "-N", "pattern"},
			expected: &CliArgs{
				Pattern:      "pattern",
				Color:        "auto",
				LineNumber:   false,
				NoLineNumber: true,
			},
		},
		{
			name: "line-number override: -N -n",
			args: []string{"-N", "-n", "pattern"},
			expected: &CliArgs{
				Pattern:      "pattern",
				Color:        "auto",
				LineNumber:   true,
				NoLineNumber: false,
			},
		},
		{
			name: "filename override: -H -I",
			args: []string{"-H", "-I", "pattern"},
			expected: &CliArgs{
				Pattern:      "pattern",
				Color:        "auto",
				WithFilename: false,
				NoFilename:   true,
				LineNumber:   false,
			},
		},
		{
			name: "filename override: -I -H",
			args: []string{"-I", "-H", "pattern"},
			expected: &CliArgs{
				Pattern:      "pattern",
				Color:        "auto",
				WithFilename: true,
				NoFilename:   false,
				LineNumber:   false,
			},
		},
		{
			name: "context override: -A 1 -C 3",
			args: []string{"-A", "1", "-C", "3", "pattern"},
			expected: &CliArgs{
				Pattern:       "pattern",
				Color:         "auto",
				BeforeContext: 3,
				AfterContext:  3,
				LineNumber:    false,
			},
		},
		{
			name: "context override: -C 3 -A 1",
			args: []string{"-C", "3", "-A", "1", "pattern"},
			expected: &CliArgs{
				Pattern:       "pattern",
				Color:         "auto",
				BeforeContext: 3,
				AfterContext:  1,
				LineNumber:    false,
			},
		},
		{
			name: "combination of short flags",
			args: []string{"-iwF", "pattern", "path1", "path2"},
			expected: &CliArgs{
				Pattern:         "pattern",
				Paths:           []string{"path1", "path2"},
				Color:           "auto",
				CaseInsensitive: true,
				WordRegexp:      true,
				FixedStrings:    true,
				LineNumber:      false,
			},
		},
		{
			name: "glob patterns accumulated",
			args: []string{"-g", "*.log", "--glob", "!error.log", "pattern"},
			expected: &CliArgs{
				Pattern:    "pattern",
				Color:      "auto",
				Globs:      []string{"*.log", "!error.log"},
				LineNumber: false,
			},
		},
		{
			name: "only-matching short and long flags",
			args: []string{"-o", "--only-matching", "pattern"},
			expected: &CliArgs{
				Pattern:      "pattern",
				Color:        "auto",
				OnlyMatching: true,
				LineNumber:   false,
			},
		},
		{
			name: "count short and long flags",
			args: []string{"-c", "--count", "pattern"},
			expected: &CliArgs{
				Pattern:    "pattern",
				Color:      "auto",
				Count:      true,
				LineNumber: false,
			},
		},
		{
			name: "quiet short and long flags",
			args: []string{"-q", "--quiet", "pattern"},
			expected: &CliArgs{
				Pattern:    "pattern",
				Color:      "auto",
				Quiet:      true,
				LineNumber: false,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// Compare relevant fields
			if !reflect.DeepEqual(got.Pattern, tc.expected.Pattern) {
				t.Errorf("Pattern mismatch: got %v, expected %v", got.Pattern, tc.expected.Pattern)
			}
			if !reflect.DeepEqual(got.Paths, tc.expected.Paths) {
				t.Errorf("Paths mismatch: got %v, expected %v", got.Paths, tc.expected.Paths)
			}
			if got.CaseInsensitive != tc.expected.CaseInsensitive {
				t.Errorf("CaseInsensitive mismatch: got %v, expected %v", got.CaseInsensitive, tc.expected.CaseInsensitive)
			}
			if got.LineNumber != tc.expected.LineNumber || got.NoLineNumber != tc.expected.NoLineNumber {
				t.Errorf("LineNumber settings mismatch: got (LineNumber=%v, NoLineNumber=%v), expected (LineNumber=%v, NoLineNumber=%v)",
					got.LineNumber, got.NoLineNumber, tc.expected.LineNumber, tc.expected.NoLineNumber)
			}
			if got.WithFilename != tc.expected.WithFilename || got.NoFilename != tc.expected.NoFilename {
				t.Errorf("Filename settings mismatch: got (WithFilename=%v, NoFilename=%v), expected (WithFilename=%v, NoFilename=%v)",
					got.WithFilename, got.NoFilename, tc.expected.WithFilename, tc.expected.NoFilename)
			}
			if got.BeforeContext != tc.expected.BeforeContext || got.AfterContext != tc.expected.AfterContext {
				t.Errorf("Context mismatch: got (B=%d, A=%d), expected (B=%d, A=%d)",
					got.BeforeContext, got.AfterContext, tc.expected.BeforeContext, tc.expected.AfterContext)
			}
			if !reflect.DeepEqual(got.Globs, tc.expected.Globs) {
				t.Errorf("Globs mismatch: got %v, expected %v", got.Globs, tc.expected.Globs)
			}
			if got.OnlyMatching != tc.expected.OnlyMatching {
				t.Errorf("OnlyMatching mismatch: got %v, expected %v", got.OnlyMatching, tc.expected.OnlyMatching)
			}
			if got.Count != tc.expected.Count {
				t.Errorf("Count mismatch: got %v, expected %v", got.Count, tc.expected.Count)
			}
			if got.Quiet != tc.expected.Quiet {
				t.Errorf("Quiet mismatch: got %v, expected %v", got.Quiet, tc.expected.Quiet)
			}
		})
	}
}

func TestParseArgsAllowsEmptyShortReplace(t *testing.T) {
	got, err := parseArgs([]string{"-r", "", "pattern"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Pattern != "pattern" {
		t.Fatalf("expected pattern %q, got %q", "pattern", got.Pattern)
	}
	if !got.HasReplace {
		t.Fatal("expected HasReplace to be true")
	}
	if got.Replace != "" {
		t.Fatalf("expected an empty replacement, got %q", got.Replace)
	}
}

func TestParseArgsAllowsEmptyPatternAndDoubleDash(t *testing.T) {
	empty, err := parseArgs([]string{""})
	if err != nil {
		t.Fatal(err)
	}
	if !empty.PatternSet || empty.Pattern != "" {
		t.Fatalf("expected an explicitly empty pattern, got %+v", empty)
	}

	dashed, err := parseArgs([]string{"--", "-x", "-file"})
	if err != nil {
		t.Fatal(err)
	}
	if dashed.Pattern != "-x" || !reflect.DeepEqual(dashed.Paths, []string{"-file"}) {
		t.Fatalf("unexpected double-dash parsing: %+v", dashed)
	}
}

func TestValidateCliArgs(t *testing.T) {
	base := func() *CliArgs { return &CliArgs{Color: "auto"} }
	tests := []struct {
		name   string
		mutate func(*CliArgs)
	}{
		{"negative before context", func(c *CliArgs) { c.BeforeContext = -1 }},
		{"negative after context", func(c *CliArgs) { c.AfterContext = -1 }},
		{"negative max count", func(c *CliArgs) { c.MaxCount = -1 }},
		{"negative max depth", func(c *CliArgs) { c.MaxDepth = -1 }},
		{"invalid color", func(c *CliArgs) { c.Color = "bogus" }},
		{"invalid sort", func(c *CliArgs) { c.SortBy = "bogus" }},
		{"unknown type", func(c *CliArgs) { c.Types = []string{"bogus"} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cli := base()
			tc.mutate(cli)
			if err := validateCliArgs(cli); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestParseArgsRecordsExplicitMaxDepth(t *testing.T) {
	cli, err := parseArgs([]string{"--max-depth", "0", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !cli.MaxDepthSet || cli.MaxDepth != 0 {
		t.Fatalf("expected explicit max-depth zero, got %+v", cli)
	}
}
