package merge_test

import (
	"bytes"
	"os"
	"strings"
	"time"

	"github.com/duanemay/logmerge/internal/merge"
	"github.com/duanemay/logmerge/internal/stamp"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var opts = stamp.Options{Loc: time.UTC, Year: 2022}

func mergeAll(o merge.Output, files ...string) string {
	var srcs []*merge.Source
	for i, f := range files {
		srcs = append(srcs, merge.NewSource(string(rune('a'+i))+".log", strings.NewReader(f), nil, opts))
	}
	var b bytes.Buffer
	Ω(merge.Merge(&b, srcs, o)).To(Succeed())
	return b.String()
}

var _ = Describe("Merge", func() {
	It("interleaves files by time", func() {
		Ω(mergeAll(merge.Output{},
			"2022-06-11T10:00:00Z a1\n2022-06-11T10:00:02Z a2\n",
			"2022-06-11T10:00:01Z b1\n2022-06-11T10:00:03Z b2\n",
		)).To(Equal("2022-06-11T10:00:00Z a1\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:02Z a2\n2022-06-11T10:00:03Z b2\n"))
	})

	It("keeps undated lines with the line above them", func() {
		Ω(mergeAll(merge.Output{},
			"2022-06-11T10:00:00Z boom\n  at Foo\n  at Bar\n2022-06-11T10:00:05Z a2\n",
			"2022-06-11T10:00:01Z b1\n",
		)).To(Equal("2022-06-11T10:00:00Z boom\n  at Foo\n  at Bar\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:05Z a2\n"))
	})

	It("keeps file order when times are equal", func() {
		Ω(mergeAll(merge.Output{FileName: true},
			"2022-06-11T10:00:00Z a1\n2022-06-11T10:00:00Z a2\n",
			"2022-06-11T10:00:00Z b1\n",
		)).To(Equal("a.log 2022-06-11T10:00:00Z a1\na.log 2022-06-11T10:00:00Z a2\nb.log 2022-06-11T10:00:00Z b1\n"))
	})

	It("compares instants across zones", func() {
		Ω(mergeAll(merge.Output{},
			"2022-06-11T18:30:00-04:00 a1\n", // 22:30Z
			"2022-06-11T22:00:00Z b1\n",
		)).To(Equal("2022-06-11T22:00:00Z b1\n2022-06-11T18:30:00-04:00 a1\n"))
	})

	It("puts lines before a file's first timestamp first", func() {
		Ω(mergeAll(merge.Output{},
			"header\n2022-06-11T10:00:01Z a1\n",
			"2022-06-11T10:00:00Z b1\n",
		)).To(Equal("header\n2022-06-11T10:00:00Z b1\n2022-06-11T10:00:01Z a1\n"))
	})

	It("handles CRLF and a missing final newline", func() {
		Ω(mergeAll(merge.Output{},
			"2022-06-11T10:00:00Z a1\r\n2022-06-11T10:00:02Z a2",
			"2022-06-11T10:00:01Z b1",
		)).To(Equal("2022-06-11T10:00:00Z a1\n2022-06-11T10:00:01Z b1\n2022-06-11T10:00:02Z a2\n"))
	})

	It("prints the timestamp and file:line", func() {
		Ω(mergeAll(merge.Output{LineNum: true, Timestamp: true},
			"2022-06-11T10:00:00Z a1\n  more\n",
		)).To(Equal("2022-06-11T10:00:00.000000Z a.log:1 2022-06-11T10:00:00Z a1\n" +
			"2022-06-11T10:00:00.000000Z a.log:2   more\n"))
	})

	It("keeps reading after the lines used to detect the format", func() {
		Ω(strings.Count(mergeAll(merge.Output{}, strings.Repeat("2022-06-11T10:00:00Z x\n", 200)), "\n")).To(Equal(200))
	})

	// The 2022 version lost a line on these two files.
	It("loses no lines from the test data", func() {
		var srcs []*merge.Source
		total := 0
		for _, name := range []string{"../../testData/file1.log", "../../testData/file2.log"} {
			data, err := os.ReadFile(name)
			Ω(err).ToNot(HaveOccurred())
			total += len(strings.Split(strings.TrimRight(string(data), "\n"), "\n"))
			srcs = append(srcs, merge.NewSource(name, bytes.NewReader(data), nil, opts))
		}
		var b bytes.Buffer
		Ω(merge.Merge(&b, srcs, merge.Output{})).To(Succeed())
		Ω(strings.Split(strings.TrimRight(b.String(), "\n"), "\n")).To(HaveLen(total))
		Ω(strings.Count(b.String(), "Line 5")).To(Equal(2))
	})
})
