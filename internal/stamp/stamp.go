// Package stamp finds and parses the date and time on a log line.
package stamp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Format is one way of writing a timestamp: a regexp with named groups, read by Parse.
// Groups: year, year2, month, mon (Jan), day, hour, hour12, ampm, min, sec, frac, tz,
// epoch (seconds) and epochms (milliseconds).
type Format struct {
	Name string
	Re   *regexp.Regexp
}

const (
	reYear  = `(?P<year>\d{4})`
	reMonth = `(?P<month>0[1-9]|1[0-2])`
	reDay   = `(?P<day>0[1-9]|[12]\d|3[01])`
	reHMS   = `(?P<hour>[01]\d|2[0-3]):(?P<min>[0-5]\d):(?P<sec>[0-5]\d|60)`
	reFrac  = `(?:[.,](?P<frac>\d{1,9}))?`
	reMon   = `(?P<mon>Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)`
)

// Presets are tried in this order when detecting a file's format.
var Presets = []Format{
	{"iso", regexp.MustCompile(reYear + `-` + reMonth + `-` + reDay + `[T ]` + reHMS + reFrac + `\s?(?P<tz>Z|[+-]\d\d:?\d\d)?`)},
	{"slash", regexp.MustCompile(reYear + `/` + reMonth + `/` + reDay + `[ T]` + reHMS + reFrac)},
	{"apache", regexp.MustCompile(reDay + `/` + reMon + `/` + reYear + `:` + reHMS + reFrac + ` (?P<tz>[+-]\d{4})`)},
	{"us", regexp.MustCompile(reMonth + `/` + reDay + `/` + reYear + `[ ,]+` + reHMS + reFrac)},
	{"syslog", regexp.MustCompile(`\b` + reMon + ` +(?P<day>[1-9]|[12]\d|3[01]) ` + reHMS + reFrac)},
	{"epochms", regexp.MustCompile(`^\[?(?P<epochms>1\d{12})\b`)},
	{"epoch", regexp.MustCompile(`^\[?(?P<epoch>1\d{9})(?:\.(?P<frac>\d{1,9}))?\b`)},
}

// Preset returns the named preset.
func Preset(name string) (Format, bool) {
	for _, f := range Presets {
		if f.Name == name {
			return f, true
		}
	}
	return Format{}, false
}

// Options fill in what a timestamp leaves out.
type Options struct {
	Loc  *time.Location // zone for timestamps without one
	Year int            // year for timestamps without one (syslog)
}

// Find returns the first timestamp on the line in this format.
func (f Format) Find(line string, o Options) (time.Time, bool) {
	m := f.Re.FindStringSubmatch(line)
	if m == nil {
		return time.Time{}, false
	}
	get := func(name string) string {
		if i := f.Re.SubexpIndex(name); i >= 0 && i < len(m) {
			return m[i]
		}
		return ""
	}
	num := func(name string) int {
		n, _ := strconv.Atoi(get(name))
		return n
	}
	if s := get("epochms"); s != "" {
		n, _ := strconv.ParseInt(s, 10, 64)
		return time.UnixMilli(n).In(o.Loc), true
	}
	if s := get("epoch"); s != "" {
		n, _ := strconv.ParseInt(s, 10, 64)
		return time.Unix(n, int64(fracNanos(get("frac")))).In(o.Loc), true
	}

	year := o.Year
	if get("year") != "" {
		year = num("year")
	} else if get("year2") != "" {
		year = 2000 + num("year2")
		if year > time.Now().Year()+1 {
			year -= 100
		}
	}
	month := num("month")
	if mon := get("mon"); mon != "" {
		month = monthIndex(mon)
	}
	hour := num("hour")
	if get("hour12") != "" {
		hour = num("hour12") % 12
		if strings.EqualFold(get("ampm"), "PM") {
			hour += 12
		}
	}
	loc := o.Loc
	if tz := get("tz"); tz != "" {
		if l, ok := zone(tz); ok {
			loc = l
		}
	}
	if month < 1 || month > 12 {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), num("day"), hour, num("min"), num("sec"), fracNanos(get("frac")), loc), true
}

func fracNanos(s string) int {
	if s == "" {
		return 0
	}
	s = (s + "000000000")[:9]
	n, _ := strconv.Atoi(s)
	return n
}

func monthIndex(mon string) int {
	for i := 1; i <= 12; i++ {
		if strings.EqualFold(time.Month(i).String()[:3], mon[:3]) {
			return i
		}
	}
	return 0
}

func zone(tz string) (*time.Location, bool) {
	if tz == "Z" || tz == "UTC" || tz == "GMT" {
		return time.UTC, true
	}
	s := strings.ReplaceAll(tz, ":", "")
	if len(s) != 5 || (s[0] != '+' && s[0] != '-') {
		return nil, false
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	if err1 != nil || err2 != nil {
		return nil, false
	}
	off := h*3600 + m*60
	if s[0] == '-' {
		off = -off
	}
	return time.FixedZone(tz, off), true
}

// FromStrftime builds a Format from a strftime-style pattern such as "%Y-%m-%d %H:%M:%S".
// Supported: %Y %y %m %d %e %b %H %I %M %S %f %p %z %Z %s and %%. Other text must match as is.
func FromStrftime(pattern string) (Format, error) {
	var b strings.Builder
	parts := map[string]string{
		"Y": reYear, "y": `(?P<year2>\d{2})`, "m": reMonth, "d": reDay,
		"e": `(?P<day>[ 1-2]?\d|3[01])`, "b": reMon,
		"H": `(?P<hour>[01]?\d|2[0-3])`, "I": `(?P<hour12>0?[1-9]|1[0-2])`,
		"M": `(?P<min>[0-5]\d)`, "S": `(?P<sec>[0-5]\d|60)`, "f": `(?P<frac>\d{1,9})`,
		"p": `(?P<ampm>(?i:AM|PM))`, "z": `(?P<tz>Z|[+-]\d\d:?\d\d)`, "Z": `(?P<tz>Z|UTC|GMT|[+-]\d\d:?\d\d)`,
		"s": `(?P<epoch>\d{9,11})`, "%": `%`,
	}
	seen := map[string]bool{}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c != '%' {
			b.WriteString(regexp.QuoteMeta(string(c)))
			continue
		}
		i++
		if i >= len(pattern) {
			return Format{}, fmt.Errorf("format %q ends with %%", pattern)
		}
		d := string(pattern[i])
		re, ok := parts[d]
		if !ok {
			return Format{}, fmt.Errorf("format %q: %%%s is not supported", pattern, d)
		}
		if d != "%" && seen[d] {
			return Format{}, fmt.Errorf("format %q: %%%s appears twice", pattern, d)
		}
		seen[d] = true
		b.WriteString(re)
	}
	if !seen["s"] && !(seen["H"] || seen["I"]) {
		return Format{}, fmt.Errorf("format %q needs an hour (%%H or %%I) or %%s", pattern)
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return Format{}, fmt.Errorf("format %q: %v", pattern, err)
	}
	return Format{Name: pattern, Re: re}, nil
}

// Parse turns a --format value into a Format: a preset name or a strftime pattern.
func Parse(value string) (Format, error) {
	if f, ok := Preset(value); ok {
		return f, nil
	}
	if !strings.Contains(value, "%") {
		names := make([]string, len(Presets))
		for i, p := range Presets {
			names[i] = p.Name
		}
		return Format{}, fmt.Errorf("unknown format %q: use one of %s, or a pattern like \"%%Y-%%m-%%d %%H:%%M:%%S\"", value, strings.Join(names, ", "))
	}
	return FromStrftime(value)
}

// Detect picks the preset that matches the most of these sample lines.
// It returns false when none matches any line.
func Detect(lines []string, o Options) (Format, bool) {
	best, bestCount := Format{}, 0
	for _, f := range Presets {
		n := 0
		for _, l := range lines {
			if _, ok := f.Find(l, o); ok {
				n++
			}
		}
		if n > bestCount {
			best, bestCount = f, n
		}
	}
	return best, bestCount > 0
}
