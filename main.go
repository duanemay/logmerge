package main

import (
	"bufio"
	"container/heap"
	"fmt"
	"github.com/duanemay/mergeByDate/model"
	"github.com/golang-module/carbon/v2"
	"github.com/urfave/cli/v2"
	"log"
	"os"
	"regexp"
)

const channelBuffer = 10

var dateTimeFormatRegEx *regexp.Regexp
var err error
var showFileNames = false
var showLineNumbers = false
var showTimestamps = false

func main() {
	dateTimeFormatRegEx, err = regexp.Compile(`(?:[1-9]\d{3}-(?:(?:0[1-9]|1[0-2])-(?:0[1-9]|1\d|2[0-8])|(?:0[13-9]|1[0-2])-(?:29|30)|(?:0[13578]|1[02])-31)|(?:[1-9]\d(?:0[48]|[2468][048]|[13579][26])|(?:[2468][048]|[13579][26])00)-02-29)T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d{3,9})?(?:Z|[+-][01]\d:[0-5]\d)`)
	if err != nil {
		log.Fatal(err)
	}

	cli.VersionPrinter = func(cCtx *cli.Context) {
		fmt.Printf("%s %s\n", cCtx.App.Name, cCtx.App.Version)
	}

	app := &cli.App{
		HideHelpCommand:        true,
		ArgsUsage:              "[files...]",
		UseShortOptionHandling: true,
		Version:                "v0.90.0",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "with-filename",
				Aliases: []string{"H"},
				Usage:   "Print the file name for each line",
				Value:   false,
			},
			&cli.BoolFlag{
				Name:    "line-number",
				Aliases: []string{"n"},
				Usage:   "Prefix each line of output with the 1-based line number within its input file, assumes --with-filename",
				Value:   false,
			},
			&cli.BoolFlag{
				Name:    "with-timestamp",
				Aliases: []string{"t"},
				Usage:   "Print the Iso8601 timestamp used to merge sort each line",
				Value:   false,
			},
		},
		Name:  "mergeByDate",
		Usage: "Merge contents of multiple files, based on any datetime stamps on each line. This is useful for merging multiple log files, where each file may have been written to concurrently.",
		Action: func(cCtx *cli.Context) error {
			showFileNames = cCtx.Bool("with-filename")
			if cCtx.Bool("line-number") {
				showFileNames = true
				showLineNumbers = true
			}
			showTimestamps = cCtx.Bool("with-timestamp")

			orchestrator(cCtx.Args().Slice())
			return nil
		},
	}

	err = app.Run(os.Args)
	if err != nil {
		log.Fatal(err)
	}
}

func orchestrator(files []string) {
	var channels []chan model.DatedLine

	// open each file, and create a channel for each
	for _, file := range files {
		c := make(chan model.DatedLine, channelBuffer)
		channels = append(channels, c)

		go readFile(file, c)
	}

	// add the first line from each channel to the heap
	pq := model.PriorityQueue{}
	for _, c := range channels {
		firstLine := <-c
		heap.Push(&pq, &firstLine)
	}

	// while the heap is not empty, output the min line, and add the next line from the same channel
	for pq.Len() > 0 {
		item := heap.Pop(&pq).(*model.DatedLine)
		outputLine(item)

		nextItem, ok := <-item.Next
		if ok {
			for nextItem.DateTime.Lte(item.DateTime) {
				outputLine(&nextItem)
				nextItem, ok = <-item.Next
			}
			if ok {
				heap.Push(&pq, &nextItem)
			}
		}

	}
}

func outputLine(item *model.DatedLine) {
	var output string
	if showTimestamps {
		output = item.DateTime.ToIso8601String() + " "
	}
	if showLineNumbers {
		output += fmt.Sprintf("%s:%d ", item.File, item.LineNumber)
	} else if showFileNames {
		output += fmt.Sprintf("%s ", item.File)
	}
	fmt.Printf("%s%s\n", output, item.Line)
}

func readFile(file string, c chan model.DatedLine) {
	f, err := os.Open(file)
	if err != nil {
		log.Fatal(err)
	}

	defer func() {
		close(c)

		err = f.Close()
		if err != nil {
			log.Fatal(err)
		}
	}()

	lineNumber := 0
	lastMatch := carbon.NewCarbon()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		lineNumber++

		indices := dateTimeFormatRegEx.FindStringIndex(line)
		if indices != nil {
			t := carbon.Parse(line[indices[0]:indices[1]])
			lastMatch = t
		}
		c <- model.DatedLine{DateTime: lastMatch, File: f.Name(), Line: line, LineNumber: lineNumber, Next: c}
	}
}
