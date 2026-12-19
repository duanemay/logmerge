// logcat merges log files into one stream, ordered by the timestamp on each line.
//
// It finds the timestamp format of each file by itself (ISO 8601, Apache, syslog and others),
// or takes one with --format. Lines without a timestamp stay with the line above them.
package main

import (
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/duanemay/logcat/internal/merge"
	"github.com/duanemay/logcat/internal/stamp"
)

var version = "dev"

const usage = `logcat: merge log files into one stream, ordered by the timestamp on each line

Usage:
  logcat [options] file...
  some-command | logcat [options] - other.log

Each file must already be in time order, as log files are. Lines without a timestamp
(stack traces, wrapped text) stay with the line above them. Lines with the same time
keep the order of the files on the command line. Files ending in .gz are read as is.
A file named - is standard input.

Options:
  -H, --with-filename     print the file name before each line
  -n, --line-number       print file:line before each line
  -t, --with-timestamp    print the time used for sorting before each line
  -f, --format FORMAT     timestamp format for every file, or FILE=FORMAT for one
                          file (repeat it for more). FORMAT is a preset name or a
                          strftime pattern such as "%d.%m.%Y %H:%M:%S"
      --tz ZONE           zone for timestamps that have none, such as UTC or
                          America/Detroit (default: this computer's zone)
  -v, --version           print the version
  -h, --help              show this help

Presets (found by themselves when --format is not given):
  iso      2022-06-11T18:16:23.123Z, 2022-06-11 18:16:23,123 (logback, log4j)
  slash    2022/06/11 18:16:23
  apache   [11/Jun/2022:18:16:23 -0400]
  us       06/11/2022 18:16:23
  syslog   Jun 11 18:16:23 (year from the file's date)
  epoch    1654985783 or 1654985783.123 at the start of the line
  epochms  1654985783123 at the start of the line

Pattern codes: %Y %y %m %d %e %b %H %I %M %S %f %p %z %Z %s %%

Examples:
  logcat app.log db.log
  logcat -Hn api-*.log
  logcat -f /var/log/syslog=syslog /var/log/syslog app.log
`

type config struct {
	out      merge.Output
	global   *stamp.Format
	perFile  map[string]*stamp.Format
	loc      *time.Location
	files    []string
	showVers bool
}

type formats []string

func (f *formats) String() string     { return strings.Join(*f, ",") }
func (f *formats) Set(v string) error { *f = append(*f, v); return nil }

var shortRun = regexp.MustCompile(`^-[Hntvh]{2,}$`)

// expandShort turns -Hn into -H -n.
func expandShort(args []string) []string {
	var out []string
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...)
		}
		if shortRun.MatchString(a) {
			for _, c := range a[1:] {
				out = append(out, "-"+string(c))
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func parseArgs(args []string, stderr io.Writer) (config, error) {
	c := config{perFile: map[string]*stamp.Format{}}
	fs := flag.NewFlagSet("logcat", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { io.WriteString(stderr, usage) }
	for _, n := range []string{"H", "with-filename"} {
		fs.BoolVar(&c.out.FileName, n, false, "")
	}
	for _, n := range []string{"n", "line-number"} {
		fs.BoolVar(&c.out.LineNum, n, false, "")
	}
	for _, n := range []string{"t", "with-timestamp"} {
		fs.BoolVar(&c.out.Timestamp, n, false, "")
	}
	var fmts formats
	for _, n := range []string{"f", "format"} {
		fs.Var(&fmts, n, "")
	}
	var tz string
	fs.StringVar(&tz, "tz", "", "")
	for _, n := range []string{"v", "version"} {
		fs.BoolVar(&c.showVers, n, false, "")
	}
	if err := fs.Parse(expandShort(args)); err != nil {
		return c, err
	}
	c.files = fs.Args()
	if c.showVers {
		return c, nil
	}
	if len(c.files) == 0 {
		return c, errors.New("no files given (use - for standard input)")
	}

	c.loc = time.Local
	if tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			return c, fmt.Errorf("bad --tz %q: %v", tz, err)
		}
		c.loc = l
	}

	isFile := map[string]bool{}
	for _, f := range c.files {
		isFile[f] = true
	}
	for _, v := range fmts {
		if name, pat, ok := strings.Cut(v, "="); ok && isFile[name] {
			f, err := stamp.Parse(pat)
			if err != nil {
				return c, err
			}
			c.perFile[name] = &f
			continue
		}
		if c.global != nil {
			return c, fmt.Errorf("--format %q: only one format for all files; use FILE=FORMAT for the others", v)
		}
		f, err := stamp.Parse(v)
		if err != nil {
			return c, err
		}
		c.global = &f
	}
	return c, nil
}

func open(name string, stdin io.Reader) (io.Reader, func() error, int, error) {
	year := time.Now().Year()
	if name == "-" {
		return stdin, func() error { return nil }, year, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, nil, 0, err
	}
	if st, err := f.Stat(); err == nil {
		year = st.ModTime().Year()
	}
	if strings.HasSuffix(name, ".gz") {
		z, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, nil, 0, fmt.Errorf("%s: %v", name, err)
		}
		return z, func() error { z.Close(); return f.Close() }, year, nil
	}
	return f, f.Close, year, nil
}

func run(c config, stdin io.Reader, stdout, stderr io.Writer) error {
	var sources []*merge.Source
	for _, name := range c.files {
		r, closer, year, err := open(name, stdin)
		if err != nil {
			return err
		}
		defer closer()
		format := c.global
		if f, ok := c.perFile[name]; ok {
			format = f
		}
		s := merge.NewSource(name, r, format, stamp.Options{Loc: c.loc, Year: year})
		if !s.Found {
			fmt.Fprintf(stderr, "logcat: %s: no timestamps found in the first lines; its lines go first (use --format to name one)\n", name)
		}
		sources = append(sources, s)
	}
	return merge.Merge(stdout, sources, c.out)
}

func main() {
	c, err := parseArgs(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "logcat:", err)
		os.Exit(2)
	}
	if c.showVers {
		fmt.Println("logcat", version)
		return
	}
	if err := run(c, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "logcat:", err)
		os.Exit(1)
	}
}
