package stamp

import (
	"testing"
	"time"
)

var opts = Options{Loc: time.UTC, Year: 2022}

func TestPresets(t *testing.T) {
	want := time.Date(2022, 6, 11, 22, 16, 23, 0, time.UTC)
	cases := []struct{ preset, line string }{
		{"iso", "2022-06-11T22:16:23Z INFO started"},
		{"iso", "2022-06-11T18:16:23-04:00 INFO started"},
		{"iso", "2022-06-11 22:16:23 INFO started"},
		{"iso", "[main] 2022-06-11T18:16:23-0400 started"},
		{"slash", "2022/06/11 22:16:23 started"},
		{"apache", `10.1.1.5 - - [11/Jun/2022:18:16:23 -0400] "GET / HTTP/1.1" 200`},
		{"us", "06/11/2022 22:16:23 started"},
		{"syslog", "Jun 11 22:16:23 host sshd[12]: hello"},
		{"epoch", "1654985783 started"},
		{"epochms", "1654985783000 started"},
	}
	for _, c := range cases {
		f, _ := Preset(c.preset)
		got, ok := f.Find(c.line, opts)
		if !ok || !got.Equal(want) {
			t.Errorf("%s %q: got %v %v, want %v", c.preset, c.line, got, ok, want)
		}
	}
}

func TestFractions(t *testing.T) {
	f, _ := Preset("iso")
	for line, ns := range map[string]int{
		"2022-06-11 22:16:23,123 x":        123000000,
		"2022-06-11T22:16:23.343432Z x":    343432000,
		"2022-06-11T22:16:23.123456789Z x": 123456789,
	} {
		got, ok := f.Find(line, opts)
		if !ok || got.Nanosecond() != ns {
			t.Errorf("%q: got %d, want %d", line, got.Nanosecond(), ns)
		}
	}
}

func TestNoZoneUsesLoc(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no zone data")
	}
	f, _ := Preset("iso")
	got, _ := f.Find("2022-06-11 18:16:23 x", Options{Loc: ny})
	if want := time.Date(2022, 6, 11, 22, 16, 23, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNoMatch(t *testing.T) {
	for _, p := range Presets {
		if _, ok := p.Find("    at com.example.Foo.bar(Foo.java:42)", opts); ok {
			t.Errorf("%s matched a stack trace line", p.Name)
		}
	}
}

func TestStrftime(t *testing.T) {
	cases := []struct{ pattern, line string }{
		{"%d.%m.%Y %H:%M:%S", "INFO 11.06.2022 22:16:23 started"},
		{"%Y%m%d-%H%M%S", "20220611-221623 started"},
		{"%b %e, %Y %I:%M:%S %p", "Jun 11, 2022 10:16:23 PM started"},
		{"%y-%m-%d %H:%M:%S %z", "22-06-11 18:16:23 -0400 started"},
		{"[%s]", "[1654985783] started"},
	}
	want := time.Date(2022, 6, 11, 22, 16, 23, 0, time.UTC)
	for _, c := range cases {
		f, err := Parse(c.pattern)
		if err != nil {
			t.Fatalf("%q: %v", c.pattern, err)
		}
		got, ok := f.Find(c.line, opts)
		if !ok || !got.Equal(want) {
			t.Errorf("%q on %q: got %v %v, want %v", c.pattern, c.line, got, ok, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{"nosuchpreset", "%Y-%m-%d", "%Q %H", "%H %H", "%H %"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) gave no error", bad)
		}
	}
}

func TestDetect(t *testing.T) {
	lines := []string{
		`10.1.1.5 - - [11/Jun/2022:18:16:23 -0400] "GET /a HTTP/1.1" 200`,
		`10.1.1.5 - - [11/Jun/2022:18:16:24 -0400] "GET /b?d=2022-01-01T00:00:00Z HTTP/1.1" 200`,
		`10.1.1.6 - - [11/Jun/2022:18:16:25 -0400] "GET /c HTTP/1.1" 200`,
	}
	f, ok := Detect(lines, opts)
	if !ok || f.Name != "apache" {
		t.Errorf("got %q %v, want apache", f.Name, ok)
	}
	if _, ok := Detect([]string{"hello", "world"}, opts); ok {
		t.Error("found a format in lines with no dates")
	}
}
