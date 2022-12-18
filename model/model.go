package model

import (
	"fmt"
	"github.com/golang-module/carbon/v2"
)

type DatedLine struct {
	DateTime   carbon.Carbon
	File       string
	Line       string
	LineNumber int
	Next       chan DatedLine
}

func (dl DatedLine) String() string {
	var output string
	output = dl.DateTime.ToIso8601String() + " "
	output += dl.DateTime.Carbon2Time().String() + " "
	output += fmt.Sprintf("%s:%d ", dl.File, dl.LineNumber)
	output += fmt.Sprintf("%s ", dl.File)

	return fmt.Sprintf("%s%s\n", output, dl.Line)
}
