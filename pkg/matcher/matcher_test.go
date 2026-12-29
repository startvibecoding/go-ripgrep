package matcher

import (
	"reflect"
	"testing"
)

func TestRegexMatcher(t *testing.T) {
	m, err := BuildMatcher("hello", false, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	line := []byte("hello world")
	if !m.Match(line) {
		t.Error("expected match")
	}

	spans := m.FindSpans(line)
	expectedSpans := [][2]int{{0, 5}}
	if !reflect.DeepEqual(spans, expectedSpans) {
		t.Errorf("expected spans %v, got %v", expectedSpans, spans)
	}
}

func TestRegexMatcherCaseInsensitive(t *testing.T) {
	m, err := BuildMatcher("hElLo", false, true, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	line := []byte("hello world")
	if !m.Match(line) {
		t.Error("expected match")
	}

	spans := m.FindSpans(line)
	expectedSpans := [][2]int{{0, 5}}
	if !reflect.DeepEqual(spans, expectedSpans) {
		t.Errorf("expected spans %v, got %v", expectedSpans, spans)
	}
}

func TestRegexMatcherWordRegexp(t *testing.T) {
	m, err := BuildMatcher("cat", false, false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if m.Match([]byte("category")) {
		t.Error("expected no match on category")
	}

	if !m.Match([]byte("a cat is here")) {
		t.Error("expected match on a cat is here")
	}
}

func TestFixedMatcher(t *testing.T) {
	m, err := BuildMatcher("world", true, false, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	line := []byte("hello world world")
	if !m.Match(line) {
		t.Error("expected match")
	}

	spans := m.FindSpans(line)
	expectedSpans := [][2]int{{6, 11}, {12, 17}}
	if !reflect.DeepEqual(spans, expectedSpans) {
		t.Errorf("expected spans %v, got %v", expectedSpans, spans)
	}
}

func TestFixedMatcherCaseInsensitive(t *testing.T) {
	m, err := BuildMatcher("WoRlD", true, true, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	line := []byte("hello world")
	if !m.Match(line) {
		t.Error("expected match")
	}

	spans := m.FindSpans(line)
	expectedSpans := [][2]int{{6, 11}}
	if !reflect.DeepEqual(spans, expectedSpans) {
		t.Errorf("expected spans %v, got %v", expectedSpans, spans)
	}
}

func BenchmarkFixedMatcherCaseInsensitive(b *testing.B) {
	m := NewFixedMatcher("ERROR", true)
	line := []byte("2026-06-26 12:34:56 [INFO] this is a line with no matches, but it has some characters")
	matchLine := []byte("2026-06-26 12:34:56 [ERROR] database connection failed, retrying...")

	b.Run("NoMatch", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = m.Match(line)
		}
	})

	b.Run("Match", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = m.Match(matchLine)
		}
	})
}

func TestFixedMatcherUnicodeCaseInsensitivePreservesOffsets(t *testing.T) {
	// Go's Unicode simple folding does not equate U+0130 with ASCII i. More
	// importantly, this must not manufacture out-of-bounds byte spans when the
	// upper- and lower-case representations have different UTF-8 lengths.
	m := NewFixedMatcher("İ", true)
	if m.Match([]byte("i")) {
		t.Fatal("U+0130 must not match ASCII i")
	}
	if spans := m.FindSpans([]byte("i")); len(spans) != 0 {
		t.Fatalf("expected no spans, got %v", spans)
	}

	kelvin := NewFixedMatcher("k", true)
	line := []byte("K")
	if !kelvin.Match(line) {
		t.Fatal("expected Kelvin sign to match k case-insensitively")
	}
	if got, want := kelvin.FindSpans(line), [][2]int{{0, 3}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected spans %v, got %v", want, got)
	}
}

func TestWordRegexpGroupsAlternation(t *testing.T) {
	m, err := BuildMatcher("cat|dog", false, false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, line := range []string{"category", "hotdog"} {
		if m.Match([]byte(line)) {
			t.Errorf("expected no whole-word match in %q", line)
		}
	}
	if !m.Match([]byte("cat dog")) {
		t.Fatal("expected whole-word matches")
	}
}

func TestWordAlphabeticSymbols(t *testing.T) {
	m, err := BuildMatcher("foo", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"ⓐfoo", "foo🄰", "🅐foo", "foo🅰"} {
		if m.Match([]byte(line)) {
			t.Errorf("unexpected whole word in %q", line)
		}
	}
	got, spans := m.Replace([]byte("ⓐfoo foo🅰 ★foo★"), []byte("X"))
	if string(got) != "ⓐfoo foo🅰 ★X★" || len(spans) != 1 {
		t.Errorf("%s %v", got, spans)
	}
}

func TestWordCapturesAndUnicode(t *testing.T) {
	m, err := BuildMatcher(`(中文|@|cat|cats)`, false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	got, spans := m.Replace([]byte("中文 中文字 @ cats cat"), []byte("[$1]"))
	if string(got) != "[中文] 中文字 [@] [cats] [cat]" || len(spans) != 4 {
		t.Fatalf("%s %v", got, spans)
	}
}
