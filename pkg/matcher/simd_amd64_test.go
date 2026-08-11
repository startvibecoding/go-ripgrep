//go:build amd64

package matcher

import (
	"bytes"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestIndexByte2SSE42(t *testing.T) {
	if !cpu.X86.HasSSE42 {
		t.Skip("SSE4.2 is not available on this CPU")
	}

	original := ActiveSIMD()
	defer func() { ForceSIMD(original) }()
	ForceSIMD(SIMDSSE42)

	tests := []struct {
		name     string
		data     []byte
		c1, c2   byte
		expected int
	}{
		{"empty", nil, 'a', 'b', -1},
		{"short hit", []byte("0123456789a"), 'a', 'b', 10},
		{"exact vector no hit", bytes.Repeat([]byte{'x'}, 16), 'a', 'b', -1},
		{"first vector hit", append(bytes.Repeat([]byte{'x'}, 15), 'b'), 'a', 'b', 15},
		{"later vector hit", append(bytes.Repeat([]byte{'x'}, 16), 'a'), 'a', 'b', 16},
		{"tail hit", append(bytes.Repeat([]byte{'x'}, 16), []byte("012b")...), 'a', 'b', 19},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IndexByte2(tc.data, tc.c1, tc.c2)
			if got != tc.expected {
				t.Fatalf("IndexByte2(%q, %q, %q) = %d, want %d", tc.data, tc.c1, tc.c2, got, tc.expected)
			}
			if got != IndexByte2Generic(tc.data, tc.c1, tc.c2) {
				t.Fatalf("SSE4.2 result differs from generic implementation: got %d", got)
			}
		})
	}
}
