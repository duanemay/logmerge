// Package merge interleaves log files by the timestamp on each line.
//
// Each file is read in order. A line with a timestamp starts a record, and the lines after it
// that have none (stack traces, wrapped text) stay with it. Records from all files are written
// oldest first. Records with the same time keep the order of the files on the command line, and
// records from one file always keep their order in that file.
package merge

import (
	"bufio"
	"container/heap"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/duanemay/logmerge/internal/stamp"
)

// detectLines is how many lines are read before choosing a file's timestamp format.
const detectLines = 50

// Line is one line of a file, without its line ending.
type Line struct {
	Number int
	Text   string
}

// Record is a dated line and the undated lines after it.
type Record struct {
	Time  time.Time
	Dated bool // false only for lines before the first timestamp in a file
	Lines []Line
}

// Source reads records from one file.
type Source struct {
	Name   string
	Format stamp.Format // set by NewSource, detected when not given
	Found  bool         // whether a format was given or detected
	opts   stamp.Options
	r      *bufio.Reader
	ahead  []string // lines read for detection, not yet used
	lineNo int
	next   *Line // dated line that starts the next record
	nextT  time.Time
	eof    bool
	err    error
}

// NewSource reads from r. With format nil the format is detected from the first lines.
func NewSource(name string, r io.Reader, format *stamp.Format, o stamp.Options) *Source {
	s := &Source{Name: name, r: bufio.NewReaderSize(r, 64*1024), opts: o}
	if format != nil {
		s.Format, s.Found = *format, true
		return s
	}
	for len(s.ahead) < detectLines {
		l, ok := s.readRaw()
		if !ok {
			break
		}
		s.ahead = append(s.ahead, l)
	}
	s.Format, s.Found = stamp.Detect(s.ahead, o)
	return s
}

func (s *Source) readRaw() (string, bool) {
	if s.eof {
		return "", false
	}
	l, err := s.r.ReadString('\n')
	if err != nil {
		s.eof = true
		if err != io.EOF {
			s.err = err
		}
		if l == "" {
			return "", false
		}
	}
	return strings.TrimRight(l, "\r\n"), true
}

func (s *Source) readLine() (Line, bool) {
	var text string
	if len(s.ahead) > 0 {
		text, s.ahead = s.ahead[0], s.ahead[1:]
	} else {
		var ok bool
		if text, ok = s.readRaw(); !ok {
			return Line{}, false
		}
	}
	s.lineNo++
	return Line{Number: s.lineNo, Text: text}, true
}

func (s *Source) when(text string) (time.Time, bool) {
	if !s.Found {
		return time.Time{}, false
	}
	return s.Format.Find(text, s.opts)
}

// Next returns the next record, or false at the end of the file.
func (s *Source) Next() (Record, bool) {
	var rec Record
	if s.next != nil {
		rec = Record{Time: s.nextT, Dated: true, Lines: []Line{*s.next}}
		s.next = nil
	}
	for {
		l, ok := s.readLine()
		if !ok {
			return rec, len(rec.Lines) > 0
		}
		if t, dated := s.when(l.Text); dated {
			if len(rec.Lines) == 0 {
				rec = Record{Time: t, Dated: true, Lines: []Line{l}}
				continue
			}
			s.next, s.nextT = &l, t
			return rec, true
		}
		rec.Lines = append(rec.Lines, l)
	}
}

// Err returns the read error that ended the file early, if any.
func (s *Source) Err() error { return s.err }

type item struct {
	rec Record
	src int
}

type queue []item

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	a, b := q[i], q[j]
	// Lines before a file's first timestamp go out first.
	if a.rec.Dated != b.rec.Dated {
		return !a.rec.Dated
	}
	if !a.rec.Time.Equal(b.rec.Time) {
		return a.rec.Time.Before(b.rec.Time)
	}
	return a.src < b.src
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)   { *q = append(*q, x.(item)) }
func (q *queue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// Output says what goes in front of each line.
type Output struct {
	FileName  bool
	LineNum   bool
	Timestamp bool
}

// Merge writes the records of all sources to w, oldest first.
func Merge(w io.Writer, sources []*Source, o Output) error {
	bw := bufio.NewWriterSize(w, 64*1024)
	q := make(queue, 0, len(sources))
	for i, s := range sources {
		if rec, ok := s.Next(); ok {
			q = append(q, item{rec, i})
		}
	}
	heap.Init(&q)
	for q.Len() > 0 {
		it := heap.Pop(&q).(item)
		s := sources[it.src]
		for _, l := range it.rec.Lines {
			if err := writeLine(bw, s.Name, l, it.rec, o); err != nil {
				return err
			}
		}
		if rec, ok := s.Next(); ok {
			heap.Push(&q, item{rec, it.src})
		}
	}
	for _, s := range sources {
		if err := s.Err(); err != nil {
			bw.Flush()
			return fmt.Errorf("%s: %w", s.Name, err)
		}
	}
	return bw.Flush()
}

func writeLine(w *bufio.Writer, name string, l Line, rec Record, o Output) error {
	if o.Timestamp {
		if rec.Dated {
			w.WriteString(rec.Time.Format("2006-01-02T15:04:05.000000Z07:00"))
		} else {
			w.WriteString(strings.Repeat("-", 32))
		}
		w.WriteByte(' ')
	}
	if o.LineNum {
		fmt.Fprintf(w, "%s:%d ", name, l.Number)
	} else if o.FileName {
		w.WriteString(name)
		w.WriteByte(' ')
	}
	w.WriteString(l.Text)
	return w.WriteByte('\n')
}
