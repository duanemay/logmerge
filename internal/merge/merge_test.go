package merge

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/duanemay/logcat/internal/stamp"
)

var opts = stamp.Options{Loc: time.UTC, Year: 2022}

func run(t *testing.T, o Output, files ...string) string {
	t.Helper()
	var srcs []*Source
	for i, f := range files {
		srcs = append(srcs, NewSource(string(rune('a'+i))+".log", strings.NewReader(f), nil, opts))
	}
	var b bytes.Buffer
	if err := Merge(&b, srcs, o); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestInterleave(t *testing.T) {
	a := "2022-06-11T10:00:00Z a1\n2022-06-11T10:00:02Z a2\n"
	b := "2022-06-11T10:00:01Z b1\n2022-06-11T10:00:03Z b2\n"
	want := "2022-06-11T10:00:00Z a1\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:02Z a2\n2022-06-11T10:00:03Z b2\n"
	if got := run(t, Output{}, a, b); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestUndatedLinesStayWithTheirRecord(t *testing.T) {
	a := "2022-06-11T10:00:00Z boom\n  at Foo\n  at Bar\n2022-06-11T10:00:05Z a2\n"
	b := "2022-06-11T10:00:01Z b1\n"
	want := "2022-06-11T10:00:00Z boom\n  at Foo\n  at Bar\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:05Z a2\n"
	if got := run(t, Output{}, a, b); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTiesKeepFileOrder(t *testing.T) {
	a := "2022-06-11T10:00:00Z a1\n2022-06-11T10:00:00Z a2\n"
	b := "2022-06-11T10:00:00Z b1\n"
	want := "a.log 2022-06-11T10:00:00Z a1\na.log 2022-06-11T10:00:00Z a2\nb.log 2022-06-11T10:00:00Z b1\n"
	if got := run(t, Output{FileName: true}, a, b); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestZonesCompareAsInstants(t *testing.T) {
	a := "2022-06-11T18:30:00-04:00 a1\n" // 22:30Z
	b := "2022-06-11T22:00:00Z b1\n"
	want := "2022-06-11T22:00:00Z b1\n2022-06-11T18:30:00-04:00 a1\n"
	if got := run(t, Output{}, a, b); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestLinesBeforeFirstStampGoFirst(t *testing.T) {
	a := "header\n2022-06-11T10:00:01Z a1\n"
	b := "2022-06-11T10:00:00Z b1\n"
	want := "header\n2022-06-11T10:00:00Z b1\n2022-06-11T10:00:01Z a1\n"
	if got := run(t, Output{}, a, b); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestNoFinalNewlineAndCRLF(t *testing.T) {
	a := "2022-06-11T10:00:00Z a1\r\n2022-06-11T10:00:02Z a2"
	b := "2022-06-11T10:00:01Z b1"
	want := "2022-06-11T10:00:00Z a1\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:02Z a2\n"
	if got := run(t, Output{}, a, b); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrefixes(t *testing.T) {
	a := "2022-06-11T10:00:00Z a1\n  more\n"
	want := "2022-06-11T10:00:00.000000Z a.log:1 2022-06-11T10:00:00Z a1\n" +
		"2022-06-11T10:00:00.000000Z a.log:2   more\n"
	if got := run(t, Output{LineNum: true, Timestamp: true}, a); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// The 2022 version lost a line on these two files.
func TestNoLinesLost(t *testing.T) {
	var srcs []*Source
	total := 0
	for _, name := range []string{"../../testData/file1.log", "../../testData/file2.log"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		total += len(strings.Split(strings.TrimRight(string(data), "\n"), "\n"))
		srcs = append(srcs, NewSource(name, bytes.NewReader(data), nil, opts))
	}
	var b bytes.Buffer
	if err := Merge(&b, srcs, Output{}); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(got) != total {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), total, b.String())
	}
	if n := strings.Count(b.String(), "Line 5"); n != 2 {
		t.Errorf("Line 5 appears %d times, want 2", n)
	}
}

func TestLongFileDetectsPastFirstLines(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("2022-06-11T10:00:00Z x\n")
	}
	got := run(t, Output{}, sb.String())
	if n := strings.Count(got, "\n"); n != 200 {
		t.Errorf("got %d lines, want 200", n)
	}
}
