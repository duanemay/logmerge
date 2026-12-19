package stamp_test

import (
	"time"

	"github.com/duanemay/logmerge/internal/stamp"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Timestamps", func() {
	opts := stamp.Options{Loc: time.UTC, Year: 2022}
	want := time.Date(2022, 6, 11, 22, 16, 23, 0, time.UTC)

	DescribeTable("presets find the time on a line",
		func(preset, line string) {
			f, ok := stamp.Preset(preset)
			Ω(ok).To(BeTrue())
			got, found := f.Find(line, opts)
			Ω(found).To(BeTrue())
			Ω(got).To(BeTemporally("==", want))
		},
		Entry("iso with Z", "iso", "2022-06-11T22:16:23Z INFO started"),
		Entry("iso with offset", "iso", "2022-06-11T18:16:23-04:00 INFO started"),
		Entry("iso with a space", "iso", "2022-06-11 22:16:23 INFO started"),
		Entry("iso mid-line, offset without colon", "iso", "[main] 2022-06-11T18:16:23-0400 started"),
		Entry("slash", "slash", "2022/06/11 22:16:23 started"),
		Entry("apache", "apache", `10.1.1.5 - - [11/Jun/2022:18:16:23 -0400] "GET / HTTP/1.1" 200`),
		Entry("us", "us", "06/11/2022 22:16:23 started"),
		Entry("syslog", "syslog", "Jun 11 22:16:23 host sshd[12]: hello"),
		Entry("epoch", "epoch", "1654985783 started"),
		Entry("epochms", "epochms", "1654985783000 started"),
	)

	DescribeTable("fractions of a second",
		func(line string, ns int) {
			f, _ := stamp.Preset("iso")
			got, ok := f.Find(line, opts)
			Ω(ok).To(BeTrue())
			Ω(got.Nanosecond()).To(Equal(ns))
		},
		Entry("logback comma", "2022-06-11 22:16:23,123 x", 123000000),
		Entry("microseconds", "2022-06-11T22:16:23.343432Z x", 343432000),
		Entry("nanoseconds", "2022-06-11T22:16:23.123456789Z x", 123456789),
	)

	It("uses the given zone when the line has none", func() {
		ny, err := time.LoadLocation("America/New_York")
		if err != nil {
			Skip("no zone data")
		}
		f, _ := stamp.Preset("iso")
		got, _ := f.Find("2022-06-11 18:16:23 x", stamp.Options{Loc: ny})
		Ω(got).To(BeTemporally("==", want))
	})

	It("finds nothing on a stack trace line", func() {
		for _, p := range stamp.Presets {
			_, ok := p.Find("    at com.example.Foo.bar(Foo.java:42)", opts)
			Ω(ok).To(BeFalse(), p.Name)
		}
	})

	DescribeTable("strftime patterns",
		func(pattern, line string) {
			f, err := stamp.Parse(pattern)
			Ω(err).ToNot(HaveOccurred())
			got, ok := f.Find(line, opts)
			Ω(ok).To(BeTrue())
			Ω(got).To(BeTemporally("==", want))
		},
		Entry("European", "%d.%m.%Y %H:%M:%S", "INFO 11.06.2022 22:16:23 started"),
		Entry("compact", "%Y%m%d-%H%M%S", "20220611-221623 started"),
		Entry("12-hour", "%b %e, %Y %I:%M:%S %p", "Jun 11, 2022 10:16:23 PM started"),
		Entry("two-digit year and zone", "%y-%m-%d %H:%M:%S %z", "22-06-11 18:16:23 -0400 started"),
		Entry("epoch", "[%s]", "[1654985783] started"),
	)

	DescribeTable("bad formats are refused",
		func(value string) {
			_, err := stamp.Parse(value)
			Ω(err).To(HaveOccurred())
		},
		Entry("unknown preset", "nosuchpreset"),
		Entry("no time", "%Y-%m-%d"),
		Entry("unknown code", "%Q %H"),
		Entry("code twice", "%H %H"),
		Entry("ends with %", "%H %"),
	)

	Describe("Detect", func() {
		It("picks the preset that matches the most lines", func() {
			f, ok := stamp.Detect([]string{
				`10.1.1.5 - - [11/Jun/2022:18:16:23 -0400] "GET /a HTTP/1.1" 200`,
				`10.1.1.5 - - [11/Jun/2022:18:16:24 -0400] "GET /b?d=2022-01-01T00:00:00Z HTTP/1.1" 200`,
				`10.1.1.6 - - [11/Jun/2022:18:16:25 -0400] "GET /c HTTP/1.1" 200`,
			}, opts)
			Ω(ok).To(BeTrue())
			Ω(f.Name).To(Equal("apache"))
		})

		It("finds nothing in lines without dates", func() {
			_, ok := stamp.Detect([]string{"hello", "world"}, opts)
			Ω(ok).To(BeFalse())
		})
	})
})
