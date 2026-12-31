package textfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"strings"

	ui "github.com/gizak/termui/v3"
	"github.com/mattn/go-runewidth"
)

// cellPopup is a scrollable, centered box showing the full value of one cell.
//
// It draws the text itself rather than using a widgets.Paragraph so the value
// is shown exactly: termui's style markup parser would otherwise eat brackets
// in values like JSON lists.
type cellPopup struct {
	ui.Block
	title  string
	src    []string // the value split into lines, before wrapping
	lines  []string // src wrapped to the box width
	offset int
}

// newCellPopup builds a popup for one cell. JSON objects and arrays (such as
// parquet lists and maps) are pretty-printed.
func newCellPopup(colName string, dataLineNum int, value string) *cellPopup {
	title := colName
	if dataLineNum > 0 {
		title = fmt.Sprintf("%s (row %d)", colName, dataLineNum)
	}
	return &cellPopup{
		Block: *ui.NewBlock(),
		title: title,
		src:   popupLines(value),
	}
}

// popupLines splits a value into the lines to show.
func popupLines(value string) []string {
	if value == "" {
		return []string{"(empty)"}
	}
	trimmed := strings.TrimSpace(value)
	if len(trimmed) > 1 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed)) {
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
			value = buf.String()
		}
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\t", "    ")
	return strings.Split(value, "\n")
}

// wrapLines hard-wraps each line to at most width terminal cells. It breaks
// mid-word on purpose: values are often sequences or IDs with no spaces.
func wrapLines(src []string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, line := range src {
		if line == "" {
			out = append(out, "")
			continue
		}
		var cur strings.Builder
		curW := 0
		for _, r := range line {
			w := runewidth.RuneWidth(r)
			if curW+w > width && curW > 0 {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += w
		}
		out = append(out, cur.String())
	}
	return out
}

// layout sizes and centers the box for a screen of cols x rows, re-wrapping
// the text to fit.
func (p *cellPopup) layout(cols, rows int) {
	longest := 0
	for _, l := range p.src {
		longest = max(longest, runewidth.StringWidth(l))
	}
	// 2 for the border, 2 for a space of padding on each side
	boxW := min(longest+4, cols-4)
	boxW = max(boxW, min(40, cols))
	boxW = min(boxW, cols)

	p.lines = wrapLines(p.src, boxW-4)

	boxH := min(len(p.lines)+2, rows-2)
	boxH = max(boxH, min(3, rows))

	x0 := (cols - boxW) / 2
	y0 := (rows - boxH) / 2
	p.SetRect(x0, y0, x0+boxW, y0+boxH)
	p.scroll(0)
}

// pageSize is the number of text lines visible at once.
func (p *cellPopup) pageSize() int {
	return max(1, p.Inner.Dy())
}

// scroll moves the view by delta lines, keeping it in range.
func (p *cellPopup) scroll(delta int) {
	p.offset += delta
	p.offset = min(p.offset, len(p.lines)-p.pageSize())
	p.offset = max(p.offset, 0)

	title := " " + p.title + " "
	if len(p.lines) > p.pageSize() {
		last := min(p.offset+p.pageSize(), len(p.lines))
		title += fmt.Sprintf("[%d-%d of %d] ", p.offset+1, last, len(p.lines))
	}
	p.Title = runewidth.Truncate(title, max(0, p.Dx()-4), "… ")
}

// Draw implements ui.Drawable.
func (p *cellPopup) Draw(buf *ui.Buffer) {
	style := ui.NewStyle(ui.ColorClear)
	buf.Fill(ui.NewCell(' ', style), p.GetRect())
	p.Block.Draw(buf)

	for y := 0; y < p.Inner.Dy() && p.offset+y < len(p.lines); y++ {
		x := p.Inner.Min.X + 1
		for _, r := range p.lines[p.offset+y] {
			w := runewidth.RuneWidth(r)
			if x+w > p.Inner.Max.X-1 {
				break
			}
			buf.SetCell(ui.NewCell(r, style), image.Pt(x, p.Inner.Min.Y+y))
			x += w
		}
	}

	hint := " Esc: close "
	if len(p.lines) > p.pageSize() {
		hint = " j/k space/b: scroll  Esc: close "
	}
	if runewidth.StringWidth(hint)+4 <= p.Dx() {
		buf.SetString(hint, p.TitleStyle, image.Pt(p.Max.X-2-runewidth.StringWidth(hint), p.Max.Y-1))
	}
}
