package goriggrep

import (
	"context"
	"github.com/startvibecoding/go-ripgrep/pkg/globset"
	"github.com/startvibecoding/go-ripgrep/pkg/ignore"
	"github.com/startvibecoding/go-ripgrep/pkg/matcher"
	"github.com/startvibecoding/go-ripgrep/pkg/printer"
	"github.com/startvibecoding/go-ripgrep/pkg/searcher"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// SearchError describes a runtime traversal or file-reading error.
type SearchError struct {
	Path string
	Err  error
}

type searchTask struct {
	seq  int
	path string
}
type searchTaskResult struct {
	seq     int
	path    string
	results []*printer.FileResult
	err     error
}

// Options specifies configurations for ripgrep search.
type Options struct {
	// Pattern settings
	Pattern         string
	IsFixed         bool
	CaseInsensitive bool
	WordRegexp      bool
	InvertMatch     bool

	// Replacement settings
	Replace    string
	HasReplace bool

	// Filtering settings
	NoIgnore       bool
	Hidden         bool
	FollowSymlinks bool
	MaxDepth       int
	Globs          []string // patterns for -g/--glob (negated ones exclude)
	Types          []string // patterns for -t/--type
	TypesNot       []string // patterns for -T/--type-not
	SearchZip      bool     // search inside compressed files

	// Sorting settings
	SortBy      string // "path", "modified", "size", or "none"
	SortReverse bool   // reverse sorting order

	// Context settings
	BeforeContext int
	AfterContext  int
	MaxCount      int // max matches per file

	// Execution settings
	Threads int // number of worker threads (0 or negative defaults to runtime.NumCPU())
}

// Search preserves the original API and discards runtime errors.
func Search(ctx context.Context, paths []string, opts Options) (<-chan printer.FileResult, error) {
	results, errors, err := SearchWithErrors(ctx, paths, opts)
	if err != nil {
		return nil, err
	}
	go func() {
		for range errors {
		}
	}()
	return results, nil
}

// SearchWithErrors streams results and reports runtime errors on the second channel.
func SearchWithErrors(ctx context.Context, paths []string, opts Options) (<-chan printer.FileResult, <-chan SearchError, error) {
	// 1. Build pattern matcher
	m, err := matcher.BuildMatcher(opts.Pattern, opts.IsFixed, opts.CaseInsensitive, opts.WordRegexp)
	if err != nil {
		return nil, nil, err
	}

	// 2. Build extra glob set (for -g/--glob filters)
	var globSet *globset.GlobSet
	if len(opts.Globs) > 0 {
		var err error
		globSet, err = globset.NewGlobSet(opts.Globs)
		if err != nil {
			return nil, nil, err
		}
	}

	// Determine threads count
	sorted := opts.SortBy != "" && opts.SortBy != "none"
	threads := opts.Threads
	if threads <= 0 {
		threads = runtime.NumCPU()
	}

	outChan := make(chan printer.FileResult, threads*2)
	filesChan := make(chan searchTask, threads*4)
	resultChan := make(chan searchTaskResult, threads*2)
	errorChan := make(chan SearchError, threads*2)
	discoveredChan := make(chan string, threads*4)
	walkDone := make(chan struct{})

	// Start workers to search files.
	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := searcher.NewSearcher(m, opts.BeforeContext, opts.AfterContext, opts.MaxCount, opts.InvertMatch)
			s.SetContext(ctx)
			if opts.HasReplace {
				s.SetReplace(opts.Replace)
			}
			if opts.SearchZip {
				s.SetSearchZip(true)
			}
			for {
				select {
				case <-ctx.Done():
					return
				case task, ok := <-filesChan:
					if !ok {
						return
					}
					started := time.Now()
					results, err := s.SearchFile(task.path)
					if err == nil {
						elapsed := time.Since(started)
						for _, result := range results {
							if result != nil {
								result.Elapsed = elapsed
							}
						}
					}
					select {
					case <-ctx.Done():
						return
					case resultChan <- searchTaskResult{seq: task.seq, path: task.path, results: results, err: err}:
					}
				}
			}
		}()
	}
	go func() { wg.Wait(); close(resultChan) }()
	go func() {
		defer close(outChan)
		defer close(errorChan)
		pending := make(map[int]searchTaskResult)
		next := 0
		emit := func(item searchTaskResult) {
			if item.err != nil {
				select {
				case <-ctx.Done():
				case errorChan <- SearchError{Path: item.path, Err: item.err}:
				}
				return
			}
			for _, result := range item.results {
				if result == nil || len(result.Matches) == 0 {
					continue
				}
				select {
				case <-ctx.Done():
				case outChan <- *result:
				}
			}
		}
		for item := range resultChan {
			if !sorted {
				emit(item)
				continue
			}
			pending[item.seq] = item
			for {
				ready, ok := pending[next]
				if !ok {
					break
				}
				delete(pending, next)
				emit(ready)
				next++
			}
		}
		<-walkDone
	}()

	// Start walking paths in a separate goroutine
	go func() {
		defer close(discoveredChan)

		for _, path := range paths {
			select {
			case <-ctx.Done():
				return
			default:
			}

			info, err := os.Lstat(path)
			if err != nil {
				select {
				case <-ctx.Done():
					return
				case errorChan <- SearchError{Path: path, Err: err}:
				}
				continue
			}

			isSymlink := (info.Mode() & os.ModeSymlink) == os.ModeSymlink
			isDir := info.IsDir()

			if isSymlink && opts.FollowSymlinks {
				resolved, err := filepath.EvalSymlinks(path)
				if err == nil {
					stat, err := os.Stat(resolved)
					if err == nil {
						isDir = stat.IsDir()
						path = resolved
					}
				}
			}

			// If explicitly passed file, we bypass the walk ignore stack but still respect global -g glob filters
			if !isDir {
				if ignore.ShouldIgnoreByType(filepath.Base(path), opts.Types, opts.TypesNot) {
					continue
				}
				if globSet != nil {
					if globSet.MatchGlobFilter(path) {
						continue
					}
				}
				select {
				case <-ctx.Done():
					return
				case discoveredChan <- path:
				}
				continue
			}

			// Walk directory
			stack := ignore.NewIgnoreStack(opts.NoIgnore, opts.Hidden, opts.MaxDepth)
			stack.LoadBaseRules(path)
			walkDir(ctx, path, stack, 1, opts.MaxDepth, opts.FollowSymlinks, globSet, discoveredChan, opts.Types, opts.TypesNot, opts.SortBy, opts.SortReverse, make(map[string]struct{}), errorChan)
		}
	}()

	go func() {
		defer close(filesChan)
		defer close(walkDone)
		if !sorted {
			seq := 0
			for path := range discoveredChan {
				select {
				case <-ctx.Done():
					return
				case filesChan <- searchTask{seq: seq, path: path}:
				}
				seq++
			}
			return
		}

		var list []string
		for path := range discoveredChan {
			list = append(list, path)
		}
		sortFiles(list, opts.SortBy, opts.SortReverse)
		for seq, path := range list {
			select {
			case <-ctx.Done():
				return
			case filesChan <- searchTask{seq: seq, path: path}:
			}
		}
	}()

	return outChan, errorChan, nil
}

func walkDir(
	ctx context.Context,
	dirPath string,
	stack *ignore.IgnoreStack,
	depth int,
	maxDepth int,
	followSymlinks bool,
	globSet *globset.GlobSet,
	filesChan chan<- string,
	types []string,
	typesNot []string,
	sortBy string,
	sortReverse bool,
	visited map[string]struct{},
	errorChan chan<- SearchError,
) {
	select {
	case <-ctx.Done():
		return
	default:
	}

	if maxDepth > 0 && depth > maxDepth {
		return
	}
	if followSymlinks {
		canonical, err := filepath.Abs(dirPath)
		if err != nil {
			return
		}
		canonical, err = filepath.EvalSymlinks(canonical)
		if err != nil {
			return
		}
		if _, ok := visited[canonical]; ok {
			return
		}
		visited[canonical] = struct{}{}
	}

	// Push current directory's ignore rules to the stack
	stack.Push(dirPath)
	defer stack.Pop()

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		select {
		case <-ctx.Done():
		case errorChan <- SearchError{Path: dirPath, Err: err}:
		}
		return
	}
	sortDirEntries(dirPath, entries, sortBy, sortReverse)

	for _, entry := range entries {
		select {
		case <-ctx.Done():
			return
		default:
		}

		name := entry.Name()
		path := filepath.Join(dirPath, name)

		isDir := entry.IsDir()
		isSymlink := (entry.Type() & os.ModeSymlink) == os.ModeSymlink

		if isSymlink && followSymlinks {
			resolved, err := filepath.EvalSymlinks(path)
			if err == nil {
				stat, err := os.Stat(resolved)
				if err == nil {
					isDir = stat.IsDir()
					path = resolved
				}
			}
		}

		// 1. Check ignore files (.gitignore, .ignore, .rgignore) & hidden rules
		if stack.IsIgnored(path, isDir) {
			continue
		}

		// 2. Check -g/--glob option filters if active
		if globSet != nil {
			shouldSkip := globSet.MatchGlobFilter(path)
			if isDir {
				shouldSkip = globSet.MatchGlobFilterDir(path)
			}
			if shouldSkip {
				continue
			}
		}

		if isDir {
			// Clone stack for subdirectories so changes to stack are scoped
			subStack := stack.Clone()
			walkDir(ctx, path, subStack, depth+1, maxDepth, followSymlinks, globSet, filesChan, types, typesNot, sortBy, sortReverse, visited, errorChan)
		} else {
			if ignore.ShouldIgnoreByType(entry.Name(), types, typesNot) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case filesChan <- path:
			}
		}
	}
}

func sortFiles(files []string, sortBy string, reverse bool) {
	info := make(map[string]os.FileInfo, len(files))
	for _, path := range files {
		if v, err := os.Stat(path); err == nil {
			info[path] = v
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		a, b := files[i], files[j]
		less := false
		switch sortBy {
		case "path":
			less = a < b
		case "size":
			ai, aok := info[a]
			bi, bok := info[b]
			if !aok || !bok || ai.Size() == bi.Size() {
				less = a < b
			} else {
				less = ai.Size() < bi.Size()
			}
		case "modified":
			ai, aok := info[a]
			bi, bok := info[b]
			if !aok || !bok || ai.ModTime().Equal(bi.ModTime()) {
				less = a < b
			} else {
				less = ai.ModTime().Before(bi.ModTime())
			}
		default:
			less = a < b
		}
		if reverse {
			return !less && a != b
		}
		return less
	})
}

func sortDirEntries(dirPath string, entries []os.DirEntry, sortBy string, reverse bool) {
	if len(entries) <= 1 || sortBy == "" || sortBy == "none" {
		return
	}

	switch sortBy {
	case "path":
		sort.Slice(entries, func(i, j int) bool {
			if reverse {
				return strings.Compare(entries[i].Name(), entries[j].Name()) > 0
			}
			return strings.Compare(entries[i].Name(), entries[j].Name()) < 0
		})
	case "modified", "size":
		type entryWithInfo struct {
			entry os.DirEntry
			info  os.FileInfo
		}
		list := make([]entryWithInfo, len(entries))
		for i, entry := range entries {
			list[i].entry = entry
			info, err := entry.Info()
			if err == nil {
				list[i].info = info
			}
		}

		sort.Slice(list, func(i, j int) bool {
			infoI, infoJ := list[i].info, list[j].info
			var cmp int
			if infoI == nil && infoJ == nil {
				cmp = strings.Compare(list[i].entry.Name(), list[j].entry.Name())
			} else if infoI == nil {
				cmp = 1
			} else if infoJ == nil {
				cmp = -1
			} else {
				if sortBy == "modified" {
					switch {
					case infoI.ModTime().Before(infoJ.ModTime()):
						cmp = -1
					case infoI.ModTime().After(infoJ.ModTime()):
						cmp = 1
					default:
						cmp = strings.Compare(list[i].entry.Name(), list[j].entry.Name())
					}
				} else { // "size"
					switch {
					case infoI.Size() < infoJ.Size():
						cmp = -1
					case infoI.Size() > infoJ.Size():
						cmp = 1
					default:
						cmp = strings.Compare(list[i].entry.Name(), list[j].entry.Name())
					}
				}
			}
			if reverse {
				return cmp > 0
			}
			return cmp < 0
		})

		for i := range list {
			entries[i] = list[i].entry
		}
	}
}
