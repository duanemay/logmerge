// Package cmd is the logmerge command line.
package cmd

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/duanemay/logmerge/internal/merge"
	"github.com/duanemay/logmerge/internal/stamp"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// version is set at build time by GoReleaser.
var version = "0.0.0-dev"

const long = `Merge log files into one stream, ordered by the timestamp on each line.

Each file must already be in time order, as log files are. Lines without a timestamp
(stack traces, wrapped text) stay with the line above them. Lines with the same time
keep the order of the files on the command line. Files ending in .gz are read as is.
A file named - is standard input.

Presets (found by themselves when --format is not given):
  iso      2022-06-11T18:16:23.123Z, 2022-06-11 18:16:23,123 (logback, log4j)
  slash    2022/06/11 18:16:23
  apache   [11/Jun/2022:18:16:23 -0400]
  us       06/11/2022 18:16:23
  syslog   Jun 11 18:16:23 (year from the file's date)
  epoch    1654985783 or 1654985783.123 at the start of the line
  epochms  1654985783123 at the start of the line

Pattern codes: %Y %y %m %d %e %b %H %I %M %S %f %p %z %Z %s %%

Defaults can be set in the environment (LOGMERGE_TZ=UTC) or in a .logmerge file
(TZ=UTC) in this folder or your home folder.`

const examples = `  logmerge app.log db.log
  logmerge -Hn api-*.log
  kubectl logs pod-a | logmerge - pod-b.log
  logmerge -f /var/log/syslog=syslog /var/log/syslog app.log`

// NewRootCmd builds the logmerge command.
func NewRootCmd() *cobra.Command {
	flags := NewRootFlags()
	c := &cobra.Command{
		Use:               "logmerge [flags] file...",
		Short:             "Merge log files into one stream, ordered by the timestamp on each line",
		Long:              long,
		Example:           examples,
		Version:           version,
		Args:              cobra.MinimumNArgs(1),
		PersistentPreRunE: initializeConfig(flags),
		RunE: func(c *cobra.Command, args []string) error {
			return run(c, flags, args)
		},
		SilenceUsage: true,
	}
	c.SetVersionTemplate("logmerge {{.Version}}\n")
	flags.addFlags(c.Flags())
	return c
}

func initializeConfig(flags *RootFlags) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		log.SetOutput(cmd.ErrOrStderr())
		log.SetFormatter(&log.TextFormatter{DisableTimestamp: true})
		log.SetLevel(log.InfoLevel)
		if flags.verbose {
			log.SetLevel(log.DebugLevel)
		}

		v := viper.New()
		if flags.configFile != "" {
			v.SetConfigFile(flags.configFile)
		} else {
			v.SetConfigName(".logmerge")
			v.AddConfigPath(".")
			v.AddConfigPath("$HOME")
		}
		v.SetConfigType("env")
		v.SetEnvPrefix("LOGMERGE")
		v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
		v.AutomaticEnv()
		if err := v.ReadInConfig(); err != nil {
			var notFound viper.ConfigFileNotFoundError
			if !errors.As(err, &notFound) && flags.configFile != "" {
				return err
			}
		}

		var err error
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			name := strings.ReplaceAll(f.Name, "-", "_")
			if err == nil && !f.Changed && f.Name != "config" && v.IsSet(name) {
				err = cmd.Flags().Set(f.Name, fmt.Sprintf("%v", v.Get(name)))
			}
		})
		return err
	}
}

type options struct {
	out     merge.Output
	global  *stamp.Format
	perFile map[string]*stamp.Format
	loc     *time.Location
}

func parseOptions(flags *RootFlags, files []string) (options, error) {
	o := options{
		out:     merge.Output{FileName: flags.fileName, LineNum: flags.lineNumber, Timestamp: flags.timestamp},
		perFile: map[string]*stamp.Format{},
		loc:     time.Local,
	}
	if flags.tz != "" {
		l, err := time.LoadLocation(flags.tz)
		if err != nil {
			return o, fmt.Errorf("bad --tz %q: %v", flags.tz, err)
		}
		o.loc = l
	}
	isFile := map[string]bool{}
	for _, f := range files {
		isFile[f] = true
	}
	for _, v := range flags.formats {
		if name, pat, ok := strings.Cut(v, "="); ok && isFile[name] {
			f, err := stamp.Parse(pat)
			if err != nil {
				return o, err
			}
			o.perFile[name] = &f
			continue
		}
		if o.global != nil {
			return o, fmt.Errorf("--format %q: only one format for all files; use FILE=FORMAT for the others", v)
		}
		f, err := stamp.Parse(v)
		if err != nil {
			return o, err
		}
		o.global = &f
	}
	return o, nil
}

func run(cmd *cobra.Command, flags *RootFlags, files []string) error {
	o, err := parseOptions(flags, files)
	if err != nil {
		return err
	}
	var sources []*merge.Source
	for _, name := range files {
		r, closer, year, err := open(name, cmd.InOrStdin())
		if err != nil {
			return err
		}
		defer closer()
		format := o.global
		if f, ok := o.perFile[name]; ok {
			format = f
		}
		s := merge.NewSource(name, r, format, stamp.Options{Loc: o.loc, Year: year})
		if s.Found {
			log.Debugf("%s: format %s", name, s.Format.Name)
		} else {
			log.Warnf("%s: no timestamps found in the first lines; its lines go first (use --format to name one)", name)
		}
		sources = append(sources, s)
	}
	return merge.Merge(cmd.OutOrStdout(), sources, o.out)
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
