# @startvibecoding/go-ripgrep (NPM Installer)

Pure Go implementation of [ripgrep](https://github.com/BurntSushi/ripgrep) (`rg`) using Go 1.27 standard-library optimizations and zero CGO dependencies.

## Installation

Install globally via npm:

```bash
npm install -g @startvibecoding/go-ripgrep
```

Or run via `npx`:

```bash
npx @startvibecoding/go-ripgrep --help
```

## Features

- **No CGO Required**: Pure Go static binary, easy single-binary deployment.
- **Standard-library acceleration**: Byte searches use Go's optimized standard-library implementation on supported platforms.
- **Match Replacement**: Full regex and literal matching replacement (`-r` / `--replace`).
- **File Type Filtering**: Pre-configured file extension rules (e.g. `-t go`, `-T rust`).
- **Ignore climbed trees**: Correct climbing and parsing of nested `.gitignore`, `.ignore`, `.rgignore` rules.
- **Decompression Search**: Search inside `.zip`, `.gz`, and `.bz2` files directly.

## Usage

```bash
rg [OPTIONS] PATTERN [PATH...]
```

For more options, run:

```bash
rg --help
```
