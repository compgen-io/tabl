package textfile

import (
	"container/list"
	"fmt"
	"io"
	"strings"
)

const linesForEstimation int = 10000

// TextViewer is a viewer for tab-delimited data, it handles formatting and showing the data on a stream
type TextViewer struct {
	txt          RecordReader
	showComments bool
	showLineNum  bool
	noHeader     bool
	minWidth     int
	maxWidth     int
	colNames     []string
	colWidth     []int
	widthPct     int
	wroteHeader  bool
}

// NewTextViewer - create a new text viewer
func NewTextViewer(f RecordReader) *TextViewer {
	return &TextViewer{
		txt:          f,
		showComments: false,
		showLineNum:  false,
		noHeader:     false,
		minWidth:     0,
		maxWidth:     0,
		colNames:     nil,
		colWidth:     nil,
		widthPct:     DefaultWidthPercentile,
	}
}

// WithWidthPercentile - size each column to fit this percent of its values
// (100 = the widest value)
func (tv *TextViewer) WithWidthPercentile(pct int) *TextViewer {
	tv.widthPct = pct
	return tv
}

// WithShowLineNum - set showing line numbers
func (tv *TextViewer) WithShowLineNum(b bool) *TextViewer {
	tv.showLineNum = b
	return tv
}

// WithShowComments - set showing comments
func (tv *TextViewer) WithShowComments(b bool) *TextViewer {
	tv.showComments = b
	return tv
}

// WithMinWidth - set min column width
func (tv *TextViewer) WithMinWidth(i int) *TextViewer {
	tv.minWidth = i
	return tv
}

// WithMaxWidth - set max column width
func (tv *TextViewer) WithMaxWidth(i int) *TextViewer {
	tv.maxWidth = i
	return tv
}

// WriteFile - format and write a delimited text file to a stream
func (tv *TextViewer) WriteFile(out io.Writer) {
	var line *TextRecord
	var err error = nil

	lines := list.New()
	est := newWidthEstimator(runeCount)

	// we will need to auto-determine the column widths

	for i := 0; i < linesForEstimation; i++ {
		line, err = tv.txt.ReadLine()
		if err != nil {
			break
		}
		lines.PushBack(line)

		if line.Values == nil {
			continue
		}

		est.add(line.Values)
	}

	tv.colNames = tv.txt.GetHeader()
	// the header gets 3 spaces of padding, values none (they are followed by "| ")
	tv.colWidth = est.widths(tv.colNames, widthOpts{
		pct:       tv.widthPct,
		minWidth:  tv.minWidth,
		maxWidth:  tv.maxWidth,
		headerPad: 3,
	})

	e := lines.Front()
	for i := 0; i < lines.Len(); i++ {
		line, _ = e.Value.(*TextRecord)
		tv.writeLine(out, line)
		e = e.Next()
	}

	// var sb strings.Builder
	for err == nil {
		line, err = tv.txt.ReadLine()
		if err != nil {
			break
		}
		tv.writeLine(out, line)
	}

	tv.txt.Close()
}

func (tv *TextViewer) writeHeader(out io.Writer) {
	for i, v := range tv.txt.GetHeader() {
		if i > 0 {
			fmt.Fprint(out, "| ")
		}

		// fmt.Fprintf(os.Stderr, "[%d] %s", i, v)
		r := []rune(v)
		s := fmt.Sprintf("%%-%ds", tv.colWidth[i])
		if len(r) <= tv.colWidth[i] {
			fmt.Fprintf(out, s+" ", string(r))
		} else {
			fmt.Fprintf(out, s+"$", string(r[:tv.colWidth[i]]))
		}
		//fmtFprintf(out, line.Values[i])
	}
	fmt.Fprint(out, "\n")

	for i := 0; i < len(tv.txt.GetHeader()); i++ {
		if i > 0 {
			fmt.Fprint(out, "=+=")
		} else if tv.showLineNum {
			fmt.Fprint(out, "====")
		}
		for j := 0; j < tv.colWidth[i]; j++ {
			fmt.Fprint(out, "=")
		}
	}
	fmt.Fprint(out, "=\n")
}

func (tv *TextViewer) writeLine(out io.Writer, line *TextRecord) {
	if line.Values == nil {
		if !tv.showComments {
			return
		}
		fmt.Fprintln(out, strings.TrimSuffix(strings.TrimSuffix(line.RawString, "\n"), "\r"))
		return
	}

	if !tv.wroteHeader {
		if tv.showLineNum {
			fmt.Fprintf(out, "[ ] ")
		}
		tv.writeHeader(out)
		tv.wroteHeader = true
	}

	if tv.showLineNum {
		fmt.Fprintf(out, "[%d] ", line.DataLineNum)
	}

	for i, v := range line.Values {
		if i > 0 {
			fmt.Fprint(out, "| ")
		}

		// fmt.Fprintf(os.Stderr, "[%d] %s", i, v)
		r := []rune(v)

		if i >= len(tv.colWidth) {
			// a row wider than any row used to size the columns
			fmt.Fprint(out, v+" ")
			continue
		}

		s := fmt.Sprintf("%%-%ds", tv.colWidth[i])
		if len(r) <= tv.colWidth[i] {
			fmt.Fprintf(out, s+" ", string(r))
		} else {
			fmt.Fprintf(out, s+"$", string(r[:tv.colWidth[i]]))
		}
		//fmtFprintf(out, line.Values[i])
	}

	fmt.Fprint(out, "\n")
}
