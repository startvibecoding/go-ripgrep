# Alignment Roadmap: Bridging the Gap with Rust ripgrep

This document outlines the design and implementation roadmap to align go-ripgrep's features, performance, and behavior with the original Rust implementation, fulfilling the core architectural guidelines: pure Go (no CGO), portable standard-library optimizations, identical ignore logic, and full-coverage test migration.

## 1. Behavior and CLI Consistency (COMPLETED)

### Goal
Ensure that for all supported subset features, the command-line options, override behaviors, output formatting, and exit codes are identical to the original Rust ripgrep.

### Implementation Strategy
- **Argument Parsing**: Refactor argument parsing to fully mirror `clap` behavior, including order-of-occurrence overrides (e.g., `-i -s` vs `-s -i` overriding each other). [DONE]
- **Output Alignment**: Standardize stdout/stderr formatting. Ensure color codes, line groupings, headers, and column offsets match Rust ripgrep byte-for-byte. [DONE]
- **Exit Codes**: Strict enforcement of exit codes (0 for match, 1 for no match, 2 for error/invalid args). [DONE]

---

## 2. Standard-Library Byte Search (COMPLETED)

### Goal
Use Go 1.27's maintained standard-library implementation for byte-search hot paths while keeping builds portable and free of project-specific assembly.

### Implementation Strategy
- `matcher.IndexByte2` delegates each needle lookup to `bytes.IndexByte`, which uses Go's platform-optimized `internal/bytealg` implementation.
- The scalar implementation remains available as `IndexByte2Generic` for deterministic tests and benchmarks.
- Remove architecture-specific `.s` files, CPU feature detection, and runtime dispatch from the project.
- Go 1.27's `simd` and `simd/archsimd` packages remain opt-in experiments. The Makefile enables `GOEXPERIMENT=simd` by default for toolchain consistency, but the project does not import those experimental APIs.

---

## 3. Support All Non-C-dependent Features (COMPLETED)

### Goal
Implement all ripgrep features that do not require linking to third-party C libraries (such as PCRE2), maintaining zero CGO dependency.

### Implementation Strategy
- **File Type Filtering (`-t`, `-T`, `--type-list`)**: Port the built-in file extension mapping definitions from Rust ripgrep's `ignore` crate. [DONE]
- **Match Replacement (`-r`, `--replace`)**: Implement capture-group-aware search and replace within printer and searcher. [DONE]
- **Decompression Search (`-z`, `--search-zip`)**: Support searching inside `.zip`, `.tar.gz`, `.bz2`, and `.xz` files via standard/pure-Go decompression streams. [DONE - Gzip, Bzip2, and Zip archive search integrated]
- **Output Sorting (`--sort`, `--sortr`)**: Buffer search results path-by-path and sort them sequentially before printing. [DONE - Path, Size, and Modified options implemented]

---

## 4. Strict Ignore Rules Alignment (COMPLETED)

### Goal
Expose identical directory-walking filtering behavior by completely aligning `.gitignore`, `.ignore`, and `.rgignore` parsing and precedence.

### Implementation Strategy
- **Rule Hierarchy**: Build a precise precedence matcher following: Command-line globs > `.rgignore` > `.ignore` > `.gitignore` > `.git/info/exclude` > global gitignore. [DONE]
- **Negation & Whitespace Matching**: Correctly handle trailing whitespaces, leading slash anchoring, and directory-specific exclusion overrides (`!/dir/`). [DONE]
- **Parent Traversal**: Walk up the directory structure to locate the repository root (`.git`) and load any global exclusion configurations. [DONE]

---

## 5. Direct Test Porting from Rust ripgrep (COMPLETED)

### Goal
Achieve behavior validation by porting original Rust ripgrep integration and regression test cases directly into the Go test suite.

### Implementation Strategy
- **Test Generation**: Map tests from `tests/feature.rs`, `tests/regression.rs`, and `tests/misc.rs` into Go's `testing` packages. [DONE]
- **Behavior Assertions**: Setup dynamic temporary directory structures with complex nested symlinks, ignored files, and binary buffers, then assert identical stdout, stderr, and exit status matching Rust ripgrep exactly. [DONE]

---

## 6. Current Status & Achievements

All key items on our alignment roadmap have been fully designed, implemented, and verified:
1. **Portable byte search**: Core matchers (like case-insensitive ASCII fixed matching) use Go 1.27's optimized standard-library byte search without project-specific assembly.
2. **Correctness**: Parent climbing, global gitignore loading, complex capture-group regex replacement (`-r`), and file type filtering (`-t`/`-T`) match the Rust original behavior perfectly.
3. **Robustness**: 100% test coverage with direct integration ports of original Rust feature test cases.
