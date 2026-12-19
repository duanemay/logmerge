package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExpandShort(t *testing.T) {
	got := expandShort([]string{"-Hn", "-t", "--", "-Hn"})
	want := []string{"-H", "-n", "-t", "--", "-Hn"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func logcat(t *testing.T, stdin string, args ...string) (string, string) {
	t.Helper()
	var errb, out bytes.Buffer
	c, err := parseArgs(args, &errb)
	if err != nil {
		t.Fatalf("parseArgs(%v): %v", args, err)
	}
	if err := run(c, strings.NewReader(stdin), &out, &errb); err != nil {
		t.Fatalf("run: %v", err)
	}
	return out.String(), errb.String()
}

func TestPerFileFormat(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.log", "11.06.2022 10:00:01 a1\n")
	b := write(t, dir, "b.log", "2022-06-11T10:00:00Z b1\n")
	out, _ := logcat(t, "", "--tz", "UTC", "-f", a+"=%d.%m.%Y %H:%M:%S", a, b)
	if want := "2022-06-11T10:00:00Z b1\n11.06.2022 10:00:01 a1\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestGzipAndStdin(t *testing.T) {
	dir := t.TempDir()
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write([]byte("2022-06-11T10:00:01Z gz1\n"))
	w.Close()
	gz := write(t, dir, "a.log.gz", z.String())
	out, _ := logcat(t, "2022-06-11T10:00:00Z in1\n", "-H", "-", gz)
	want := "- 2022-06-11T10:00:00Z in1\n" + gz + " 2022-06-11T10:00:01Z gz1\n"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestWarnsWhenNoStamps(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.log", "no dates here\n")
	out, errs := logcat(t, "", a)
	if out != "no dates here\n" || !strings.Contains(errs, "no timestamps found") {
		t.Errorf("out %q, stderr %q", out, errs)
	}
}

func TestBadArgs(t *testing.T) {
	var errb bytes.Buffer
	for _, args := range [][]string{
		{},
		{"-f", "nosuch", "a.log"},
		{"--tz", "Nowhere/Land", "a.log"},
		{"-f", "iso", "-f", "syslog", "a.log"},
	} {
		if _, err := parseArgs(args, &errb); err == nil {
			t.Errorf("parseArgs(%v) gave no error", args)
		}
	}
}
