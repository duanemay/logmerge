# Log Merge 

This is a simple tool to merge multiple log files into one, by datetime stamps.

It uses a K-way merge algorithm, assuming the files were written to in time ascending order. Lines with no datetime stamp are assumed to have the same datetime stamp as the previous line. Lines without or with the same datetime stamp are written immediately after the line above it in the same file. This is to preserve output of things like stack traces.

## Usage

```
NAME:
   mergeByDate - Merge contents of multiple files, based on any datetime stamps on each line. This is useful for merging multiple log files, where each file may have been written to concurrently.

USAGE:
   mergeByDate [global options] [files...]

VERSION:
   v0.90.0

GLOBAL OPTIONS:
   --with-filename, -H   Print the file name for each line (default: false)
   --line-number, -n     Prefix each line of output with the 1-based line number within its input file, assumes --with-filename (default: false)
   --with-timestamp, -t  Print the Iso8601 timestamp used to merge sort each line (default: false)
   --help, -h            show help (default: false)
   --version, -v         print the version (default: false)
```