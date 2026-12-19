package cmd

import "github.com/spf13/pflag"

// RootFlags holds the command-line options.
type RootFlags struct {
	configFile string
	fileName   bool
	lineNumber bool
	timestamp  bool
	formats    []string
	tz         string
	verbose    bool
}

func NewRootFlags() *RootFlags {
	return &RootFlags{}
}

func (f *RootFlags) addFlags(fs *pflag.FlagSet) {
	fs.StringVar(&f.configFile, "config", "", "config file (default: .logmerge in this folder or your home folder)")
	fs.BoolVarP(&f.fileName, "with-filename", "H", false, "print the file name before each line")
	fs.BoolVarP(&f.lineNumber, "line-number", "n", false, "print file:line before each line")
	fs.BoolVarP(&f.timestamp, "with-timestamp", "t", false, "print the time used for sorting before each line")
	fs.StringArrayVarP(&f.formats, "format", "f", nil, "timestamp format for every file, or FILE=FORMAT for one file (repeat for more):\na preset name or a strftime pattern such as \"%d.%m.%Y %H:%M:%S\"")
	fs.StringVar(&f.tz, "tz", "", "zone for timestamps that have none, such as UTC or America/Detroit (default: local)")
	fs.BoolVar(&f.verbose, "verbose", false, "say which format was found for each file")
}
