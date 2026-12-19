# logmerge

Merge log files into one stream, ordered by the timestamp on each line.

When a problem spans several services, each one writes its own log. `logmerge` reads them all
and prints every line in time order, so you can follow what happened across them.

- **Finds the timestamp format by itself** for each file: ISO 8601 and RFC 3339, logback and
  log4j (`2022-06-11 18:16:23,123`), Apache access logs, syslog, US dates, `2022/06/11`, and Unix
  epoch seconds or milliseconds. Files can use different formats.
- **Override it** with `--format`, for every file or for one file, using a preset name or a
  strftime pattern.
- **Keeps multi-line entries together.** A line with no timestamp (a stack trace, wrapped text)
  stays with the line above it.
- **Compares instants**, so `18:30-04:00` sorts after `22:00Z`. Timestamps with no zone use
  `--tz`, or this computer's zone.
- **Stable.** Lines with the same time keep the order of the files on the command line, and
  lines from one file never change order.
- Reads `.gz` files as they are, and `-` for standard input.
- Streams: it holds one entry per file in memory, so file size doesn't matter.

## Install

```sh
brew install duanemay/tap/logmerge
```

Or download a binary from the [releases](https://github.com/duanemay/logmerge/releases) page
(macOS on Apple Silicon, Linux on amd64 and arm64), or build it with Go:

```sh
go install github.com/duanemay/logmerge@latest
```

## Usage

```
logmerge [options] file...
some-command | logmerge [options] - other.log

  -H, --with-filename     print the file name before each line
  -n, --line-number       print file:line before each line
  -t, --with-timestamp    print the time used for sorting before each line
  -f, --format FORMAT     timestamp format for every file, or FILE=FORMAT for one
                          file (repeat it for more)
      --tz ZONE           zone for timestamps that have none (default: local)
      --config FILE       config file (default: .logmerge here or in your home folder)
      --verbose           say which format was found for each file
  -v, --version           print the version
  -h, --help              show this help
```

Short flags combine: `-Hn` is `-H -n`.

### Defaults

Any flag can get a default from the environment, as `LOGMERGE_` plus the flag name in capitals
with `_` for `-`, or from a `.logmerge` file in this folder or your home folder:

```sh
export LOGMERGE_TZ=UTC
# or, in ~/.logmerge
TZ=UTC
WITH_FILENAME=true
```

### Examples

```sh
logmerge app.log db.log
logmerge -Hn api-*.log
logmerge -t app.log.1.gz app.log
kubectl logs pod-a | logmerge - pod-b.log
logmerge --tz UTC -f '/var/log/legacy.log=%d.%m.%Y %H:%M:%S' /var/log/legacy.log app.log
```

## Timestamp formats

| Preset | Example |
|---|---|
| `iso` | `2022-06-11T18:16:23.123Z`, `2022-06-11 18:16:23,123`, `2022-06-11T18:16:23-0400` |
| `slash` | `2022/06/11 18:16:23` |
| `apache` | `[11/Jun/2022:18:16:23 -0400]` |
| `us` | `06/11/2022 18:16:23` |
| `syslog` | `Jun 11 18:16:23` (the year comes from the file's date) |
| `epoch` | `1654985783` or `1654985783.123` at the start of the line |
| `epochms` | `1654985783123` at the start of the line |

Without `--format`, logmerge reads the first 50 lines of each file and picks the preset that
matches the most of them. If none matches, it says so, and that file's lines come out first.

A pattern uses these codes: `%Y` (2022), `%y` (22), `%m`, `%d`, `%e` (day, may be space-padded),
`%b` (Jun), `%H`, `%I` (12-hour), `%M`, `%S`, `%f` (fraction of a second), `%p` (AM/PM), `%z`
(`-0400`, `-04:00` or `Z`), `%Z` (also `UTC`, `GMT`), `%s` (epoch seconds) and `%%`.

## Development

Built like chatgpt-cli: [cobra](https://github.com/spf13/cobra) and pflag for the command
line, [viper](https://github.com/spf13/viper) for defaults from the environment or a config
file, [logrus](https://github.com/sirupsen/logrus) for warnings, and tests in
[Ginkgo](https://onsi.github.io/ginkgo/) and [Gomega](https://onsi.github.io/gomega/).

```sh
make test       # gofmt check, go vet, Ginkgo suites with -race
make build      # target/logmerge
make snapshot   # local GoReleaser build into dist/, nothing published
```

Releases run from GitHub: **Actions > Release > Run workflow**, then pick patch, minor or
major. The workflow tags the next version, builds the binaries with GoReleaser and updates the
`logmerge` cask in [duanemay/homebrew-tap](https://github.com/duanemay/homebrew-tap). It needs a
`GH_PAT` secret that can push to this repo and to the tap.

## History

Started in Rust, rewritten in Go in 2022 as `mergeByDate`, and rebuilt in December 2026 as
`logmerge`: format detection, `--format`, cobra and Ginkgo, no goroutines, and a fix for a line that the old merge
could drop.
