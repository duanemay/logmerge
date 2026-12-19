package cmd_test

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"

	"github.com/duanemay/logmerge/cmd"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// execute runs logmerge with args and stdin, and returns what it wrote to stdout and stderr.
func execute(args []string, stdin string) (string, string, error) {
	c := cmd.NewRootCmd()
	var out, errb bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&errb)
	c.SetIn(bytes.NewBufferString(stdin))
	c.SetArgs(args)
	err := c.Execute()
	return out.String(), errb.String(), err
}

var _ = Describe("Root Command", func() {
	var dir string

	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		Ω(os.WriteFile(p, []byte(body), 0o644)).To(Succeed())
		return p
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		GinkgoT().Chdir(dir) // keep a .logmerge file in the repo or home folder out of the tests
		GinkgoT().Setenv("HOME", dir)
	})

	It("has the expected flags", func() {
		f := cmd.NewRootCmd().Flags()
		for _, name := range []string{"with-filename", "line-number", "with-timestamp", "format", "tz", "config", "verbose"} {
			Ω(f.Lookup(name)).ToNot(BeNil(), name)
		}
		Ω(f.ShorthandLookup("H").Name).To(Equal("with-filename"))
		Ω(f.ShorthandLookup("f").Name).To(Equal("format"))
	})

	It("prints the version", func() {
		out, _, err := execute([]string{"--version"}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal("logmerge 0.0.0-dev\n"))
	})

	It("needs at least one file", func() {
		_, _, err := execute(nil, "")
		Ω(err).To(HaveOccurred())
	})

	It("takes combined short flags", func() {
		a := write("a.log", "2022-06-11T10:00:00Z a1\n")
		out, _, err := execute([]string{"-Hn", a}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal(a + ":1 2022-06-11T10:00:00Z a1\n"))
	})

	It("takes a format for one file", func() {
		a := write("a.log", "11.06.2022 10:00:01 a1\n")
		b := write("b.log", "2022-06-11T10:00:00Z b1\n")
		out, _, err := execute([]string{"--tz", "UTC", "-f", a + "=%d.%m.%Y %H:%M:%S", a, b}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal("2022-06-11T10:00:00Z b1\n11.06.2022 10:00:01 a1\n"))
	})

	It("reads .gz files and standard input", func() {
		var z bytes.Buffer
		w := gzip.NewWriter(&z)
		_, _ = w.Write([]byte("2022-06-11T10:00:01Z gz1\n"))
		Ω(w.Close()).To(Succeed())
		gz := write("a.log.gz", z.String())
		out, _, err := execute([]string{"-H", "-", gz}, "2022-06-11T10:00:00Z in1\n")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal("- 2022-06-11T10:00:00Z in1\n" + gz + " 2022-06-11T10:00:01Z gz1\n"))
	})

	It("warns about a file with no timestamps", func() {
		a := write("a.log", "no dates here\n")
		out, errs, err := execute([]string{a}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal("no dates here\n"))
		Ω(errs).To(ContainSubstring("no timestamps found"))
	})

	It("names the detected format with --verbose", func() {
		a := write("a.log", "Jun 11 10:00:00 host x\n")
		_, errs, err := execute([]string{"--verbose", a}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(errs).To(ContainSubstring("format syslog"))
	})

	It("takes the zone from LOGMERGE_TZ", func() {
		GinkgoT().Setenv("LOGMERGE_TZ", "Nowhere/Land")
		a := write("a.log", "2022-06-11 10:00:00 x\n")
		_, _, err := execute([]string{a}, "")
		Ω(err).To(MatchError(ContainSubstring("Nowhere/Land")))
	})

	It("takes defaults from a .logmerge file", func() {
		Ω(os.WriteFile(filepath.Join(dir, ".logmerge"), []byte("WITH_FILENAME=true\n"), 0o644)).To(Succeed())
		a := write("a.log", "2022-06-11T10:00:00Z a1\n")
		out, _, err := execute([]string{a}, "")
		Ω(err).ToNot(HaveOccurred())
		Ω(out).To(Equal(a + " 2022-06-11T10:00:00Z a1\n"))
	})

	DescribeTable("refuses bad options",
		func(args ...string) {
			a := write("a.log", "2022-06-11T10:00:00Z a1\n")
			_, _, err := execute(append(args, a), "")
			Ω(err).To(HaveOccurred())
		},
		Entry("unknown format", "-f", "nosuch"),
		Entry("unknown zone", "--tz", "Nowhere/Land"),
		Entry("two formats for all files", "-f", "iso", "-f", "syslog"),
	)
})
