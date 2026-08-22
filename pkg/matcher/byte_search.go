package matcher

import "bytes"

// IndexByte2 returns the index of the first occurrence of either c1 or c2 in
// b, or -1 if neither byte is present. Each single-byte lookup is delegated to
// the Go standard library, which selects the platform's optimized byte search
// implementation without project-specific assembly or CPU feature dispatch.
func IndexByte2(b []byte, c1, c2 byte) int {
	if c1 == c2 {
		return bytes.IndexByte(b, c1)
	}

	first := bytes.IndexByte(b, c1)
	second := bytes.IndexByte(b, c2)
	switch {
	case first < 0:
		return second
	case second < 0 || first < second:
		return first
	default:
		return second
	}
}

// IndexByte2Generic is the allocation-free scalar implementation retained for
// callers that need a predictable baseline for comparisons or benchmarks.
func IndexByte2Generic(b []byte, c1, c2 byte) int {
	for i, c := range b {
		if c == c1 || c == c2 {
			return i
		}
	}
	return -1
}
