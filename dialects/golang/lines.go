package golang

import (
	"go/scanner"
	"go/token"
	"maps"
	"slices"
	"strings"
)

// codeLines lists, in order, the lines of a file that hold code: at least one character that is
// neither whitespace nor part of a comment, the lines of code SonarQube counts as ncloc. A line
// with code and a trailing comment holds code.
type codeLines []int

// codeLinesOf reads the tokens of a source the parser has already accepted, comments skipped,
// and marks the lines they are written on. The scanner's errors are ignored: the parser has
// already judged the file.
func codeLinesOf(source []byte) codeLines {
	file := token.NewFileSet().AddFile("", -1, len(source))
	var reader scanner.Scanner
	reader.Init(file, source, nil, 0)
	marked := map[int]bool{}
	position, written, literal := reader.Scan()
	for written != token.EOF {
		markCode(marked, file.Line(position), written, literal)
		position, written, literal = reader.Scan()
	}
	maps.DeleteFunc(marked, func(_ int, code bool) bool { return !code })
	return slices.Sorted(maps.Keys(marked))
}

// markCode marks the line a token starts on and, for a literal that spans lines (a raw string),
// each further line of it that holds a character other than whitespace. A semicolon the scanner
// inserts at the end of a line is not written in the source and marks nothing. A line found
// without code is recorded as false, so that a mark already made on it stays.
func markCode(marked map[int]bool, line int, written token.Token, literal string) {
	if written == token.SEMICOLON && literal == "\n" {
		return
	}
	marked[line] = true
	for offset, text := range strings.Split(literal, "\n") {
		marked[line+offset] = marked[line+offset] || strings.TrimSpace(text) != ""
	}
}

// within counts the lines of code from the line of start to the line of end, both included.
func (c codeLines) within(start, end token.Position) int {
	first, _ := slices.BinarySearch(c, start.Line)
	beyond, _ := slices.BinarySearch(c, end.Line+1)
	return beyond - first
}
