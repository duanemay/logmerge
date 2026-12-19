// logcat merges log files into one stream, ordered by the timestamp on each line.
package main

import (
	"os"

	"github.com/duanemay/logcat/cmd"
)

func main() {
	if err := cmd.NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
