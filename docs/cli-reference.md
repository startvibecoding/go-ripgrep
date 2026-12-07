# CLI Reference

Complete reference for the go-ripgrep command-line interface.

## Synopsis

```
rg [OPTIONS] PATTERN [PATH...]
rg [OPTIONS] -e PATTERN [PATH...]
rg [OPTIONS] -F STRING [PATH...]
rg [OPTIONS] -f PATTERNFILE [PATH...]
cat FILE | rg [OPTIONS] PATTERN
```

## Arguments

### `PATTERN`

The search pattern. By default, this is interpreted as a regular expression. Use `-F` to treat it as a literal string. An empty pattern is valid. Use `--` before a pattern that starts with `-`.

### `PATH...`

One or more files or directories to search. Defaults to the current directory (`.`) if not specified. Use `-` to read from stdin. Explicitly named files bypass ignore, type, and glob filters.

## Options

### Pattern Options

#### `-i, --ignore-case`

Perform case-insensitive matching. By default, searches are case-sensitive.

```bash
rg -i "hello"  # Matches: Hello, HELLO, hello, hElLo
```

#### `-s, --case-sensitive`

Force case-sensitive matching. This overrides `-i` if both are specified.

```bash
rg -s -i "Hello"  # Only matches "Hello", not "hello" or "HELLO"
```

#### `-w, --word-regexp`

Only match whole words. The match must be surrounded by word boundaries (letters, digits, underscores, or start/end of line).

```bash
rg -w "test"      # Matches "test" but not "testing" or "test123"
rg -w "func"      # Matches "func" but not "function"
```

#### `-F, --fixed-strings`

Treat the pattern as a literal string rather than a regular expression. Special regex characters are not interpreted.

```bash
rg -F "user.name"     # Matches literal "user.name", not "userXname"
rg -F "$var + 1"      # Matches literal "$var + 1"
```

#### `-v, --invert-match`

Select lines that do not match the pattern.

```bash
rg -v "TODO"      # Show all lines that don't contain "TODO"
rg -v "^$" file   # Show all non-empty lines
```

#### `-r, --replace REPLACE`

Replace matching portions of lines with the provided replacement string. Regular expression searches support capture groups (e.g., `$1`, `$2`, etc.).

```bash
rg -r "Holmes" "Sherlock"                 # Replaces Sherlock with Holmes in matched output
rg -r "Dr. $1" "(\w+) Watson"             # Supports regex capture groups
rg -o -r "Mycroft" "Sherlock"              # Replaces and shows only matching portions
```

### File Filtering Options

#### `-g, --glob GLOB`

Include or exclude files and directories matching the given glob pattern. The last matching glob wins. An explicit inclusion overrides ignore rules on the matched entry.

Glob patterns follow `.gitignore` syntax:
- `*` matches anything except `/`
- `**` matches anything including `/`
- `?` matches any single character except `/`
- `[abc]` matches any character in the set
- `[!abc]` matches any character not in the set
- `!` prefix negates the pattern (excludes matching files)

```bash
# Include only Go files
rg -g "*.go" "pattern"

# Exclude minified files
rg -g "!*.min.js" "pattern"

# Include specific directory
rg -g "src/**" "pattern"

# Exclude directories
rg -g "!vendor/" -g "!node_modules/" "pattern"

# Combine include and exclude
rg -g "*.go" -g "!*_test.go" "func"
```

#### `--hidden`

Search hidden files and directories (those starting with `.`). By default, hidden files are skipped.

```bash
rg --hidden "secret" .env
```

#### `--no-ignore`

Don't respect ignore files (`.gitignore`, `.ignore`, `.rgignore`). By default, files matching patterns in these files are skipped.

```bash
rg --no-ignore "node_modules"  # Search even if node_modules is gitignored
```

#### `-L, --follow`

Follow symbolic links. By default, symbolic links are not followed.

```bash
rg -L "pattern" ./links
```

#### `--max-depth NUM`

Maximum directory depth to search. `0` means only the specified paths (no recursion).

```bash
rg --max-depth 2 "pattern"    # Search at most 2 levels deep
rg --max-depth 1 "pattern" .  # Only current directory, no subdirectories
```

#### `-t, --type TYPE`

Only search files matching the specified type. Multiple types can be selected.

```bash
rg -t go "main"              # Only search within Go (*.go) files
rg -t rust -t cpp "assert"   # Search only in Rust and C++ files
```

#### `-T, --type-not TYPE`

Exclude files matching the specified type from the search.

```bash
rg -T python "debug"         # Search all files EXCEPT Python files
```

#### `--type-list`

List all supported file type definitions and their mapped glob patterns, then exit.

```bash
rg --type-list
```

#### `-z, --search-zip`

Search inside compressed files and archives (`.zip`, `.gz`, `.bz2`). This runs entirely in-memory using pure Go streams, avoiding writing temporary files to disk.

```bash
rg -z "error_log" backup.zip  # Search inside zip archive
rg -z "pattern" logs.tar.gz   # Search inside compressed tarballs/gz files
```

### Sorting Options

#### `--sort BY`

Sort search results sequentially instead of concurrently. The options are:
- `path` — Sort by file path (alphabetically)
- `modified` — Sort by file last modification time
- `size` — Sort by file size
- `none` — Do not sort (default)

**Note:** Specifying `--sort` buffers file discovery and emits results in order. File searches may still run on multiple workers.

```bash
rg --sort path "pattern"      # Sort results alphabetically by path
rg --sort modified "pattern"  # Sort results by modification time
```

#### `--sortr BY`

Same as `--sort`, but sorts the results in reverse order.

```bash
rg --sortr size "pattern"     # Sort results by size, largest first
```

### Context Options

#### `-A, --after-context NUM`

Show NUM lines after each matching line.

```bash
rg -A 3 "error"  # Show 3 lines after each "error" match
```

#### `-B, --before-context NUM`

Show NUM lines before each matching line.

```bash
rg -B 2 "error"  # Show 2 lines before each "error" match
```

#### `-C, --context NUM`

Show NUM lines before and after each matching line. Equivalent to `-A NUM -B NUM`.

```bash
rg -C 5 "TODO"  # Show 5 lines of context around each "TODO"
```

#### `-m, --max-count NUM`

Limit the number of matching lines per file. An explicit zero skips the search and exits with status 1.

```bash
rg -m 1 "error"  # Show only the first match per file
```

### Output Options

#### `-n, --line-number`

Show line numbers for each match. This is enabled by default.

#### `-N, --no-line-number`

Suppress line numbers in output.

```bash
rg -N "pattern"  # Output without line numbers
```

#### `-H, --with-filename`

Show the file path for each match. This is enabled by default when searching multiple files.

#### `-I, --no-filename`

Suppress the file path in output.

```bash
rg -I "pattern" ./single-file.txt
```

#### `--column`

Show the 1-based column number of the first match on each line.

```bash
rg --column "TODO"
# Output: file.go:10:5:// TODO: fix this
#              ^line ^column
```

#### `--heading`

Group matches under file path headings. When enabled, the file path is printed once on its own line, followed by matching lines.

```
src/main.go
10:func main() {
15:    // main logic
```

This is the default when outputting to a terminal.

#### `--no-heading`

Don't print file headings. Each match line includes the file path.

```
src/main.go:10:func main() {
src/main.go:15:    // main logic
```

#### `--color WHEN`

Control when to use ANSI color codes in output.

- `always` — Always use colors
- `never` — Never use colors
- `auto` — Use colors when outputting to a terminal (default)

```bash
rg --color always "pattern" | less -R  # Force colors for piping to less
rg --color never "pattern" > results.txt  # No colors for file output
```

Colors used:
- **Magenta** — File paths
- **Green** — Line numbers
- **Red, bold** — Matched text

#### `--json`

Output results as newline-delimited JSON (NDJSON). File and stdin searches end with a summary that counts all searched inputs, including those without matches.

Output format:

```json
{"type":"begin","data":{"path":{"text":"file.go"}}}
{"type":"match","data":{"path":{"text":"file.go"},"lines":{"text":"matched line\n"},"line_number":10,"absolute_offset":120,"submatches":[{"match":{"text":"pattern"},"start":5,"end":12}]}}
{"type":"context","data":{"path":{"text":"file.go"},"lines":{"text":"context line\n"},"line_number":11,"absolute_offset":133,"submatches":[]}}
{"type":"end","data":{"path":{"text":"file.go"},"binary_offset":null,"stats":{"elapsed":{"secs":0,"nanos":123456,"human":"0.000123s"},"searches":1,"searches_with_match":1,"bytes_searched":1000,"bytes_printed":0,"matched_lines":1,"matches":1}}}
{"type":"summary","data":{"elapsed_total":{"secs":0,"nanos":123456,"human":"0.000123s"},"stats":{"elapsed":{"secs":0,"nanos":123456,"human":"0.000123s"},"searches":1,"searches_with_match":1,"bytes_searched":1000,"bytes_printed":0,"matched_lines":1,"matches":1}}}
```

Paths and content containing invalid UTF-8 are represented with `{"bytes":"<base64>"}` instead of `{"text":"..."}`.

### Performance Options

#### `-j, --threads NUM`

Number of worker threads to use for searching. Defaults to the number of CPU cores.

```bash
rg -j 4 "pattern"  # Use 4 threads
```

### General Options

#### `-h, --help`

Print the help message and exit.

#### `-V, --version`

Print the version information and exit.

```
go-ripgrep 15.1.0-go
```

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | One or more matches were found |
| `1` | No matches were found |
| `2` | An error occurred (invalid arguments, pattern compilation error, etc.) |

## Environment Variables

Currently, go-ripgrep does not read environment variables for configuration. All options must be specified via command-line flags.

## Ignore File Priority

When determining whether to ignore a file, the following priority is used (highest to lowest):

1. `.rgignore` — ripgrep-specific ignore rules
2. `.ignore` — generic ignore rules
3. `.gitignore` — Git ignore rules

Rules in deeper directories override rules in parent directories. A negated pattern (`!`) in a deeper file can un-ignore a file that was ignored by a parent file.

## Glob Pattern Syntax

Glob patterns follow `.gitignore` conventions:

| Pattern | Meaning |
|---------|---------|
| `*` | Match anything except `/` |
| `**` | Match anything including `/` |
| `?` | Match any single character except `/` |
| `[abc]` | Match any character in the set |
| `[a-z]` | Match any character in the range |
| `[!abc]` | Match any character not in the set |
| `!pattern` | Negate the pattern |

### Anchoring

- Patterns without `/` are matched against the filename only
- Patterns with `/` are matched against the full path
- Patterns starting with `/` are anchored to the search root

```bash
rg -g "*.go" "pattern"      # Matches any .go file in any directory
rg -g "/src/*.go" "pattern" # Matches .go files only in src/ at root
rg -g "src/**" "pattern"    # Matches anything under src/
```
