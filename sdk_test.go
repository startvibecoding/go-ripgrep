package goriggrep

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSDKSearch(t *testing.T) {
	// Create a temp workspace
	tmpDir, err := os.MkdirTemp("", "goriggrep-sdk-")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create some files
	fileA := filepath.Join(tmpDir, "fileA.txt")
	if err := os.WriteFile(fileA, []byte("hello world\nlearning golang\n"), 0644); err != nil {
		t.Fatalf("failed to write fileA: %v", err)
	}

	fileB := filepath.Join(tmpDir, "fileB.log")
	if err := os.WriteFile(fileB, []byte("error: connection reset\nhello server\n"), 0644); err != nil {
		t.Fatalf("failed to write fileB: %v", err)
	}

	// Create an ignored file
	fileC := filepath.Join(tmpDir, "fileC.tmp")
	if err := os.WriteFile(fileC, []byte("hello hidden\n"), 0644); err != nil {
		t.Fatalf("failed to write fileC: %v", err)
	}

	// Create .gitignore
	gitignore := filepath.Join(tmpDir, ".gitignore")
	if err := os.WriteFile(gitignore, []byte("*.tmp\n"), 0644); err != nil {
		t.Fatalf("failed to write .gitignore: %v", err)
	}

	// Run SDK Search
	opts := Options{
		Pattern: "hello",
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, opts)
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	var results []string
	for res := range resultsChan {
		results = append(results, res.Path)
		if len(res.Matches) == 0 {
			t.Errorf("file result had no matches: %s", res.Path)
		}
	}

	// We expect fileA.txt and fileB.log to be found. fileC.tmp should be ignored.
	if len(results) != 2 {
		t.Errorf("expected 2 files with matches, got %d: %v", len(results), results)
	}

	// Run search with glob exclusion
	optsWithGlob := Options{
		Pattern: "hello",
		Globs:   []string{"!*.log"},
	}

	resultsChan2, err := Search(context.Background(), []string{tmpDir}, optsWithGlob)
	if err != nil {
		t.Fatalf("search with glob failed to initialize: %v", err)
	}

	results2 := 0
	for range resultsChan2 {
		results2++
	}

	// With !*.log, only fileA.txt should be matched (fileC.tmp still ignored by gitignore).
	if results2 != 1 {
		t.Errorf("expected 1 file with matches under glob exclusion, got %d", results2)
	}
}

func BenchmarkSearch(b *testing.B) {
	// Create a temp workspace with 50 files
	tmpDir, err := os.MkdirTemp("", "goriggrep-bench-")
	if err != nil {
		b.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	for i := 0; i < 50; i++ {
		filePath := filepath.Join(tmpDir, "file_"+strconv.Itoa(i)+".txt")
		content := strings.Repeat("hello world and standard golang package\nthis is a test line\nanother line with match here\n", 100)
		_ = os.WriteFile(filePath, []byte(content), 0644)
	}

	for _, mode := range []string{"Full", "CountOnly"} {
		b.Run(mode, func(b *testing.B) {
			opts := Options{Pattern: "golang", CountOnly: mode == "CountOnly"}
			for b.Loop() {
				results, err := Search(context.Background(), []string{tmpDir}, opts)
				if err != nil {
					b.Fatal(err)
				}
				var lines int
				for res := range results {
					lines += res.Stats.Matches
				}
				if lines != 5000 {
					b.Fatalf("got %d matching lines", lines)
				}
			}
		})
	}
}

func TestSDKResultModes(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "hits"), filepath.Join(dir, "miss")}
	for index, text := range []string{"hit hit\nhit\n", "miss\n"} {
		if err := os.WriteFile(paths[index], []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name                                         string
		countOnly, includeUnmatched                  bool
		maxCount, files, lines, details, occurrences int
	}{
		{"default", false, false, 0, 1, 2, 2, 3},
		{"count", true, false, 0, 1, 2, 0, 0},
		{"all", false, true, 0, 2, 2, 2, 3},
		{"firstPerFile", true, true, 1, 2, 1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results, errs, err := SearchWithErrors(context.Background(), paths, Options{Pattern: "hit", CountOnly: tc.countOnly, IncludeUnmatched: tc.includeUnmatched, MaxCount: tc.maxCount, SortBy: "path"})
			if err != nil {
				t.Fatal(err)
			}
			files := 0
			for res := range results {
				if files >= tc.files || res.Path != paths[files] {
					t.Fatalf("unexpected file %q", res.Path)
				}
				if files == 0 && (res.Stats.Matches != tc.lines || len(res.Matches) != tc.details || res.Stats.MatchOccurrences != tc.occurrences) {
					t.Fatalf("unexpected matched result %+v", res)
				}
				if files == 1 && (res.Stats.Matches != 0 || res.Stats.BytesSearched != 5) {
					t.Fatalf("unexpected unmatched result %+v", res)
				}
				files++
			}
			for err := range errs {
				t.Error(err)
			}
			if files != tc.files {
				t.Fatalf("got %d files, want %d", files, tc.files)
			}
		})
	}
}

func TestSDKSearchPositiveGlobTraversesDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	nestedDir := filepath.Join(tmpDir, "nested")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nested dir: %v", err)
	}

	targetFile := filepath.Join(nestedDir, "main.go")
	if err := os.WriteFile(targetFile, []byte("package main\n// TODO: fix me\n"), 0644); err != nil {
		t.Fatalf("failed to write target file: %v", err)
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "TODO",
		Globs:   []string{"*.go"},
	})
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	var paths []string
	for res := range resultsChan {
		paths = append(paths, res.Path)
	}

	if !reflect.DeepEqual(paths, []string{targetFile}) {
		t.Fatalf("expected only %q, got %v", targetFile, paths)
	}
}

func TestSDKSearchExplicitFileBypassesTypeFilters(t *testing.T) {
	tmpDir := t.TempDir()
	textFile := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(textFile, []byte("needle\n"), 0644); err != nil {
		t.Fatalf("failed to write text file: %v", err)
	}

	resultsChan, err := Search(context.Background(), []string{textFile}, Options{
		Pattern: "needle",
		Types:   []string{"go"},
	})
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	var count int
	for res := range resultsChan {
		count++
		if res.Path != textFile {
			t.Fatalf("expected explicit file %q, got %q", textFile, res.Path)
		}
	}
	if count != 1 {
		t.Fatalf("expected one result for an explicitly named file, got %d", count)
	}
}

func TestSortDirEntriesReversePath(t *testing.T) {
	tmpDir := t.TempDir()
	for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(name), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("failed to read dir: %v", err)
	}

	sortDirEntries(tmpDir, entries, "path", true)

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	expected := []string{"gamma.txt", "beta.txt", "alpha.txt"}
	if !reflect.DeepEqual(names, expected) {
		t.Fatalf("expected %v, got %v", expected, names)
	}
}

func TestSDKSearchCancellationStopsWork(t *testing.T) {
	tmpDir := t.TempDir()
	largeFile := filepath.Join(tmpDir, "large.txt")
	content := strings.Repeat("line without match\n", 200000)
	if err := os.WriteFile(largeFile, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write large file: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	resultsChan, err := Search(ctx, []string{largeFile}, Options{
		Pattern: "never-matches",
		Threads: 1,
	})
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	cancel()

	done := make(chan struct{})
	go func() {
		for range resultsChan {
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("search did not stop promptly after cancellation")
	}
}

func TestSDKSearchSortByPath(t *testing.T) {
	tmpDir := t.TempDir()

	// Create files in unsorted order
	files := []string{"c.txt", "a.txt", "b.txt"}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte("needle\n"), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "needle",
		SortBy:  "path",
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	var paths []string
	for res := range resultsChan {
		paths = append(paths, filepath.Base(res.Path))
	}

	if len(paths) != 3 {
		t.Fatalf("expected 3 results, got %d: %v", len(paths), paths)
	}

	// Should be sorted alphabetically
	if paths[0] != "a.txt" || paths[1] != "b.txt" || paths[2] != "c.txt" {
		t.Errorf("expected sorted order [a.txt, b.txt, c.txt], got %v", paths)
	}
}

func TestSDKSearchSortReverse(t *testing.T) {
	tmpDir := t.TempDir()

	files := []string{"c.txt", "a.txt", "b.txt"}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte("needle\n"), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern:     "needle",
		SortBy:      "path",
		SortReverse: true,
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	var paths []string
	for res := range resultsChan {
		paths = append(paths, filepath.Base(res.Path))
	}

	if len(paths) != 3 {
		t.Fatalf("expected 3 results, got %d: %v", len(paths), paths)
	}

	if paths[0] != "c.txt" || paths[1] != "b.txt" || paths[2] != "a.txt" {
		t.Errorf("expected reverse sorted order [c.txt, b.txt, a.txt], got %v", paths)
	}
}

func TestSDKSearchReplace(t *testing.T) {
	tmpDir := t.TempDir()

	if err := os.WriteFile(filepath.Join(tmpDir, "test.txt"), []byte("hello world\nfoo bar\n"), 0644); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern:    "world",
		IsFixed:    true,
		Replace:    "earth",
		HasReplace: true,
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	var found bool
	for res := range resultsChan {
		found = true
		if len(res.Matches) != 1 {
			t.Errorf("expected 1 match, got %d", len(res.Matches))
		}
		if res.Matches[0].Line != "hello earth" {
			t.Errorf("expected 'hello earth', got %q", res.Matches[0].Line)
		}
	}

	if !found {
		t.Error("expected to find a match")
	}
}

func TestSDKSearchMaxDepth(t *testing.T) {
	tmpDir := t.TempDir()

	nestedDir := filepath.Join(tmpDir, "level1", "level2", "level3")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nested dirs: %v", err)
	}

	// Write a matching file at each level
	for _, dir := range []string{tmpDir, filepath.Join(tmpDir, "level1"), nestedDir} {
		if err := os.WriteFile(filepath.Join(dir, "match.txt"), []byte("needle\n"), 0644); err != nil {
			t.Fatalf("failed to write file: %v", err)
		}
	}

	resultsChan, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern:  "needle",
		MaxDepth: 1,
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	count := 0
	for range resultsChan {
		count++
	}

	// With MaxDepth=1, we should only find the file in tmpDir root
	// (level1/matches.txt is at depth 2, so it's skipped)
	if count != 1 {
		t.Errorf("expected 1 file with MaxDepth=1, got %d", count)
	}

	// With MaxDepth=2, we should also find the file in level1
	resultsChan2, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern:  "needle",
		MaxDepth: 2,
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	count2 := 0
	for range resultsChan2 {
		count2++
	}

	if count2 != 2 {
		t.Errorf("expected 2 files with MaxDepth=2, got %d", count2)
	}
}

func TestSDKSearchFollowSymlinkCycleTerminates(t *testing.T) {
	tmpDir := t.TempDir()
	nested := filepath.Join(tmpDir, "nested")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatalf("failed to create nested directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "match.txt"), []byte("needle\n"), 0644); err != nil {
		t.Fatalf("failed to write match file: %v", err)
	}
	if err := os.Symlink(tmpDir, filepath.Join(nested, "loop")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	results, err := Search(ctx, []string{tmpDir}, Options{
		Pattern:        "needle",
		FollowSymlinks: true,
		Threads:        1,
	})
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	count := 0
	for range results {
		count++
	}
	if count != 1 {
		t.Fatalf("expected one physical file result, got %d", count)
	}
}

func TestSDKSearchWithErrorsReportsMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	results, errors, err := SearchWithErrors(context.Background(), []string{missing}, Options{
		Pattern: "needle",
	})
	if err != nil {
		t.Fatalf("search failed to initialize: %v", err)
	}

	for range results {
		t.Fatal("expected no results for a missing path")
	}

	var reported []SearchError
	for searchErr := range errors {
		reported = append(reported, searchErr)
	}
	if len(reported) != 1 {
		t.Fatalf("expected one runtime error, got %d: %v", len(reported), reported)
	}
	if reported[0].Path != missing {
		t.Fatalf("expected error path %q, got %q", missing, reported[0].Path)
	}
}

func TestSDKSearchSortByPathAcrossDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	left := filepath.Join(tmpDir, "z-dir")
	right := filepath.Join(tmpDir, "a-dir")
	if err := os.MkdirAll(left, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(right, 0755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(left, "a.txt"),
		filepath.Join(right, "z.txt"),
	} {
		if err := os.WriteFile(path, []byte("needle\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	results, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "needle",
		SortBy:  "path",
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	var paths []string
	for result := range results {
		paths = append(paths, result.Path)
	}
	want := []string{filepath.Join(right, "z.txt"), filepath.Join(left, "a.txt")}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("expected global path order %v, got %v", want, paths)
	}
}

func TestSDKSearchSortBySizeAcrossDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	smallDir := filepath.Join(tmpDir, "small")
	largeDir := filepath.Join(tmpDir, "large")
	if err := os.MkdirAll(smallDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(largeDir, 0755); err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(smallDir, "match.txt")
	large := filepath.Join(largeDir, "match.txt")
	if err := os.WriteFile(small, []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(large, []byte(strings.Repeat("x", 100)+"needle\n"), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "needle",
		SortBy:  "size",
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	var paths []string
	for result := range results {
		paths = append(paths, result.Path)
	}
	if !reflect.DeepEqual(paths, []string{small, large}) {
		t.Fatalf("expected global size order [%s, %s], got %v", small, large, paths)
	}
}

func TestSDKSearchSkipsSpecialFilesAndHonorsSymlinkMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("FIFO test requires Unix")
	}
	tmpDir := t.TempDir()
	root := filepath.Join(tmpDir, "root")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	regular := filepath.Join(root, "regular.txt")
	if err := os.WriteFile(regular, []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(tmpDir, "target.txt")
	if err := os.WriteFile(target, []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	fifo := filepath.Join(root, "fifo")
	if err := exec.Command("mkfifo", fifo).Run(); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	results, err := Search(ctx, []string{root}, Options{Pattern: "needle", Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for result := range results {
		paths = append(paths, result.Path)
	}
	if want := []string{regular}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("expected only %v without following symlinks, got %v", want, paths)
	}

	results, err = Search(context.Background(), []string{root}, Options{Pattern: "needle", FollowSymlinks: true, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	paths = nil
	for result := range results {
		paths = append(paths, result.Path)
	}
	want := []string{link, regular}
	sort.Strings(paths)
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("expected link and regular paths, got %v", paths)
	}
}

func TestSDKSearchWithErrorsAllowsSequentialDraining(t *testing.T) {
	paths := []string{
		"/definitely/missing/1",
		"/definitely/missing/2",
		"/definitely/missing/3",
		"/definitely/missing/4",
		"/definitely/missing/5",
	}
	results, errors, err := SearchWithErrors(context.Background(), paths, Options{Pattern: "x", Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		for range results {
		}
		count := 0
		for range errors {
			count++
		}
		done <- count
	}()
	select {
	case count := <-done:
		if count != len(paths) {
			t.Fatalf("expected %d errors, got %d", len(paths), count)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("search deadlocked while draining errors after results")
	}
}

func TestSDKSearchExplicitMaxDepthZeroSkipsDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "root.txt"), []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	results, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "needle", MaxDepth: 0, MaxDepthSet: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for result := range results {
		t.Fatalf("expected no results at explicit max-depth zero, got %+v", result)
	}
}

func TestSDKSearchDirectoryOnlyGlob(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmpDir, "vendor"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(tmpDir, "a.txt"), filepath.Join(tmpDir, "vendor", "v.txt")} {
		if err := os.WriteFile(path, []byte("needle\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	results, err := Search(context.Background(), []string{tmpDir}, Options{
		Pattern: "needle", Globs: []string{"!vendor/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for result := range results {
		if filepath.Base(result.Path) != "a.txt" {
			t.Fatalf("expected vendor directory to be excluded, got %q", result.Path)
		}
	}
}

func TestSearchRejectsNegativeContext(t *testing.T) {
	_, _, err := SearchWithErrors(context.Background(), []string{"."}, Options{
		Pattern: "x", BeforeContext: -1,
	})
	if err == nil {
		t.Fatal("expected negative before-context to be rejected")
	}
}

func TestSearchErrorUnwrap(t *testing.T) {
	sentinel := errors.New("sentinel")
	searchErr := SearchError{Path: "file.txt", Err: sentinel}
	if !errors.Is(searchErr, sentinel) {
		t.Fatal("expected SearchError to unwrap its underlying error")
	}
	if got := searchErr.Error(); !strings.Contains(got, "file.txt") || !strings.Contains(got, "sentinel") {
		t.Fatalf("expected path and cause in error text, got %q", got)
	}
}

func TestSearchWithErrorsCancellationReleasesErrorForwarder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	paths := []string{"/missing/sdk/cancel/1", "/missing/sdk/cancel/2", "/missing/sdk/cancel/3"}
	results, errs, err := SearchWithErrors(ctx, paths, Options{Pattern: "x", Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	for range results {
	}
	cancel()

	done := make(chan struct{})
	go func() {
		for range errs {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("error channel did not close after cancellation")
	}
}

func TestCancelDuringDiscoveryAndSortedDelivery(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "input")
	if err := os.WriteFile(file, []byte("hit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for range 128 {
		paths = append(paths, file, filepath.Join(dir, "missing"))
	}
	for _, order := range []string{"none", "path"} {
		t.Run(order, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			results, failures, err := SearchWithErrors(ctx, paths, Options{Pattern: "hit", Threads: 2, SortBy: order})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := <-results; !ok {
				t.Fatal("expected a result before cancellation")
			}
			cancel()
			timeout := time.After(3 * time.Second)
			for results != nil || failures != nil {
				select {
				case _, ok := <-results:
					if !ok {
						results = nil
					}
				case _, ok := <-failures:
					if !ok {
						failures = nil
					}
				case <-timeout:
					t.Fatal("search did not finish after cancellation")
				}
			}
		})
	}
}

func TestSDKSearchZipEmitsPartialResultsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	good, err := zw.Create("good.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = good.Write([]byte("needle\n"))
	bad, err := zw.Create("bad.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = bad.Write([]byte("bad\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	data := buf.Bytes()
	localSig := []byte{'P', 'K', 3, 4}
	firstLocal := bytes.Index(data, localSig)
	if firstLocal < 0 {
		t.Fatal("missing first local header")
	}
	secondLocalRel := bytes.Index(data[firstLocal+4:], localSig)
	if secondLocalRel < 0 {
		t.Fatal("missing second local header")
	}
	secondLocal := firstLocal + 4 + secondLocalRel
	binary.LittleEndian.PutUint16(data[secondLocal+8:secondLocal+10], 99)
	centralSig := []byte{'P', 'K', 1, 2}
	firstCentral := bytes.Index(data, centralSig)
	if firstCentral < 0 {
		t.Fatal("missing first central header")
	}
	secondCentralRel := bytes.Index(data[firstCentral+4:], centralSig)
	if secondCentralRel < 0 {
		t.Fatal("missing second central header")
	}
	secondCentral := firstCentral + 4 + secondCentralRel
	binary.LittleEndian.PutUint16(data[secondCentral+10:secondCentral+12], 99)

	path := filepath.Join(t.TempDir(), "test.zip")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	results, errs, err := SearchWithErrors(context.Background(), []string{path}, Options{
		Pattern: "needle", SearchZip: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var matches []string
	for result := range results {
		matches = append(matches, result.Path)
	}
	var searchErrors []SearchError
	for searchErr := range errs {
		searchErrors = append(searchErrors, searchErr)
	}
	if want := []string{path + "//good.txt"}; !reflect.DeepEqual(matches, want) {
		t.Fatalf("expected valid ZIP entry results %v, got %v", want, matches)
	}
	if len(searchErrors) != 1 || !strings.Contains(searchErrors[0].Error(), "bad.txt") {
		t.Fatalf("expected bad entry error, got %v", searchErrors)
	}
}
