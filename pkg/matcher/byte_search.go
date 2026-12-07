package matcher

import "bytes"

// IndexByte2 returns the index of the first occurrence of either c1 or c2 in
// b, or -1 if neither byte is present.
func IndexByte2(b []byte, c1, c2 byte) int {
	if c1 == c2 {
		return bytes.IndexByte(b, c1)
	}

	return IndexByte2Generic(b, c1, c2)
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
