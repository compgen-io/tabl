package textfile

import (
	"container/list"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/compgen-io/tabl/support"
	ui "github.com/gizak/termui/v3"
	"github.com/gizak/termui/v3/widgets"
	"github.com/mattn/go-runewidth"
	tb "github.com/nsf/termbox-go"
)

const maxLines = 20000

// TextPager is a viewer for tab-delimited data, it handles formatting and showing the data on a stream
type TextPager struct {
	txt           RecordReader
	showComments  bool
	showLineNum   bool
	minWidth      int
	maxWidth      int
	colNames      []string
	colWidth      []int
	lines         *list.List
	topRow        *list.Element
	activeRow     int
	leftCol       int
	visibleRows   int
	visibleCols   int
	colSticky     []bool
	colSelectMode bool
	activeCol     int // position in colOrder() of the highlighted column
	searchQuery   string
	widthPct      int
	expand        bool
}

// compactWidth is how wide inactive columns are in expand mode (unless --min
// is set, which is used instead)
const compactWidth = 10

// NewTextPager - create a new text viewer
func NewTextPager(f RecordReader) *TextPager {
	return &TextPager{
		txt:           f,
		showComments:  false,
		showLineNum:   false,
		minWidth:      0,
		maxWidth:      0,
		colNames:      nil,
		colWidth:      nil,
		lines:         list.New(),
		activeRow:     1,
		leftCol:       0,
		visibleRows:   0,
		visibleCols:   0,
		colSticky:     nil,
		colSelectMode: false,
		activeCol:     0,
		widthPct:      DefaultWidthPercentile,
	}
}

// WithWidthPercentile - size each column to fit this percent of its values
// (100 = the widest value)
func (tv *TextPager) WithWidthPercentile(pct int) *TextPager {
	tv.widthPct = pct
	return tv
}

// WithExpand - start in expand mode: inactive columns are narrow and the
// active column is shown at its full width
func (tv *TextPager) WithExpand(b bool) *TextPager {
	tv.expand = b
	return tv
}

// WithShowLineNum - set showing line numbers
func (tv *TextPager) WithShowLineNum(b bool) *TextPager {
	tv.showLineNum = b
	return tv
}

// WithMinWidth - set min column width
func (tv *TextPager) WithMinWidth(i int) *TextPager {
	tv.minWidth = i
	return tv
}

// WithMaxWidth - set max column width
func (tv *TextPager) WithMaxWidth(i int) *TextPager {
	tv.maxWidth = i
	return tv
}

// load - loads the initial set of data from the textfile, estimates the column sizes, and sets the header names
func (tv *TextPager) load() {
	est := newWidthEstimator(displayWidth)

	for i := 0; i < linesForEstimation; {
		line, err := tv.txt.ReadLine()
		if err != nil {
			break
		}
		if line.Values == nil {
			continue
		}
		// only incr here to avoid counting comments
		i++

		tv.lines.PushBack(line)
		est.add(line.Values)
	}

	tv.topRow = tv.lines.Front()

	header := tv.txt.GetHeader()
	tv.colWidth = est.widths(header, widthOpts{
		pct:       tv.widthPct,
		minWidth:  tv.minWidth,
		maxWidth:  tv.maxWidth,
		headerPad: 3,
		valuePad:  3,
	})

	// rows can be wider than the header; name the extra columns by number
	tv.colNames = make([]string, len(tv.colWidth))
	copy(tv.colNames, header)
	for j := len(header); j < len(tv.colNames); j++ {
		tv.colNames[j] = fmt.Sprintf("%d", j+1)
	}
	tv.colSticky = make([]bool, len(tv.colWidth))
}

// Show - format and show the data as a table that can scroll with user-interaction
func (tv *TextPager) Show() {

	tv.load()
	// fmt.Printf("Loaded %d lines\n", tv.lines.Len())
	// return

	if err := ui.Init(); err != nil {
		log.Fatalf("failed to initialize termui: %v", err)
	}
	// Force a consistent color mode across terminals (tmux/screen on RHEL8 can default poorly).
	tb.SetOutputMode(tb.Output256)
	// Disable mouse capture so the terminal's native text selection works.
	tb.SetInputMode(tb.InputEsc)
	defer ui.Close()

	// width, height, err := terminal.GetSize(0)
	// if err != nil {
	// 	panic(err)
	// }

	width, height := ui.TerminalDimensions()

	tbl := widgets.NewTable()
	tbl.TextStyle = ui.NewStyle(ui.ColorWhite)
	tbl.SetRect(0, 0, width, height)
	tbl.RowSeparator = false
	tbl.FillRow = true
	tbl.Border = false

	tv.visibleRows = height
	tv.visibleCols = width
	tv.updateTable(tbl)
	ui.Render(tbl)

	p0 := widgets.NewParagraph()
	p0.SetRect(0, 0, width, 3)
	p0.Border = true

	helpText := `[tabl                                        help](mod:reverse)
------------------------------------------------
q,Ctrl-C,ESC      Quit the program
/                 Search (highlights matches)
n                 Find next match
Enter             Show the full contents of the
                  highlighted cell
e                 Toggle expand mode: the
                  highlighted column is shown
                  full width, others shrink
m                 Mark a line
c                 Clear marked lines
s                 Save all marked lines to 
                  a file
x                 Select "sticky" columns
                  To select sticky columns, use 
                  arrow keys and hit space to 
                  toggle on/off.

[Navigation]
h,left-arrow      Move left a column  
j,down-arrow      Move down a row
k,up-arrow        Move up a row  
l,right-arrow     Move right a column  
0 / $             First / last column
space             Move down a page
b                 Move up a page

ESC to hide help text
`
	p1 := widgets.NewParagraph()
	p1.SetRect(0, 0, 50, strings.Count(helpText, "\n")+2)
	p1.Border = true
	p1.Text = helpText

	var popup *cellPopup

	state := "view"
	query := ""
	savePath := ""
	saveError := ""

	lastMatchCol := 0

	events := ui.PollEvents()
	for e := range events {
		// fmt.Printf("%v\n", e)
		if state == "cell" {
			switch e.ID {
			case "q", "<Escape>", "<Enter>", "<C-c>":
				state = "view"
				popup = nil
				ui.Render(tbl)
			case "j", "<Down>":
				popup.scroll(1)
				ui.Render(popup)
			case "k", "<Up>":
				popup.scroll(-1)
				ui.Render(popup)
			case "<Space>", "<PageDown>":
				popup.scroll(popup.pageSize())
				ui.Render(popup)
			case "b", "<PageUp>":
				popup.scroll(-popup.pageSize())
				ui.Render(popup)
			case "g", "<Home>":
				popup.scroll(-len(popup.lines))
				ui.Render(popup)
			case "G", "<End>":
				popup.scroll(len(popup.lines))
				ui.Render(popup)
			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width
				tv.updateTable(tbl)
				p0.SetRect(0, 0, tv.visibleCols, 3)
				popup.layout(tv.visibleCols, tv.visibleRows)
				ui.Render(tbl, popup)
			}
		} else if state == "help" {
			switch e.ID {
			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width
				tv.updateTable(tbl)
				ui.Render(tbl)

				p0.Text = " Search: " + query
				p0.SetRect(0, 0, tv.visibleCols, 3)

				ui.Render(p1)
			case "q", "<Escape>", "<Space>":
				state = "view"
				ui.Render(tbl)
			}
		} else if state == "search" {
			switch e.ID {
			case "<C-c>", "<Escape>":
				tb.HideCursor()
				state = "view"
				query = ""
				ui.Render(tbl)
			case "<Backspace>":
				if len(query) > 0 {
					query = query[:len(query)-1]
				}
				p0.Text = " Search: " + query
				tb.SetCursor(len(p0.Text)+1, 1)
				ui.Render(p0)
			case "<Enter>":
				tb.HideCursor()
				if query == "" {
					tv.searchQuery = ""
					state = "view"
					tv.updateTable(tbl)
					ui.Render(tbl)
					break
				}
				found := false
				cancelled := false
				origTop := tv.topRow
				origActive := tv.activeRow

				p0.Text = " Searching... (Ctrl-C to cancel)"
				ui.Render(p0)

				for el := tv.topRow; !found && el != nil; el = el.Next() {
					// check for cancel events (non-blocking)
					select {
					case ev := <-events:
						if ev.ID == "<C-c>" || ev.ID == "<Escape>" {
							cancelled = true
						}
					default:
					}
					if cancelled {
						break
					}

					line, ok := el.Value.(*TextRecord)
					if !ok || line == nil || line.Values == nil {
						continue
					}
					for i, v := range line.Values {
						if el == tv.topRow && i <= lastMatchCol {
							continue
						}
						if strings.Contains(v, query) {
							found = true
							tv.activeCol = tv.posOf(i)
							tv.ensureActiveVisible()
							tv.topRow = el
							tv.activeRow = 1
							lastMatchCol = i
							break
						}
					}
					if !found && el.Next() == nil && !tv.txt.IsEOF() {
						l, err := tv.txt.ReadLine()
						if err != nil {
							break
						}
						tv.lines.PushBack(l)
					}
				}
				if cancelled {
					p0.Text = " Search cancelled"
					ui.Render(p0)
					tv.topRow = origTop
					tv.activeRow = origActive
				} else if !found {
					p0.Text = " Not found!"
					ui.Render(p0)
					tv.topRow = origTop
					tv.activeRow = origActive
				} else {
					for tv.lines.Len() > maxLines {
						tv.lines.Remove(tv.lines.Front())
					}
					tv.searchQuery = query
					state = "view"
					tv.updateTable(tbl)
					ui.Render(tbl)
				}

			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width

				tv.updateTable(tbl)
				ui.Render(tbl)

				p0.Text = " Search: " + query
				p0.SetRect(0, 0, tv.visibleCols, 3)
				tb.SetCursor(len(p0.Text)+1, 1)
				ui.Render(p0)
			default:
				if e.ID == "<Space>" || (e.ID[0:1] != "<" && e.ID[len(e.ID)-1:] != ">") {
					if e.ID == "<Space>" {
						query += " "
					} else {
						query += e.ID
					}
					p0.Text = " Search: " + query
					tb.SetCursor(len(p0.Text)+1, 1)
					ui.Render(p0)
				}
			}
		} else if state == "save" {
			switch e.ID {
			case "<C-c>", "<Escape>":
				tb.HideCursor()
				state = "view"
				query = ""
				ui.Render(tbl)
			case "<Backspace>":
				if len(savePath) > 0 {
					savePath = savePath[:len(savePath)-1]
				}
				p0.Text = " Save marked rows to file: " + savePath
				tb.SetCursor(len(p0.Text)+1, 1)
				ui.Render(p0)
			case "<Enter>":
				_, err := os.Stat(savePath)
				if os.IsNotExist(err) {
					// save the file, it doesn't exist

					err := tv.saveToFile(savePath)

					if err != nil {
						saveError = err.Error()
						state = "save_error"
						p0.Text = " Error: " + saveError
						p0.SetRect(0, 0, tv.visibleCols, 3)
						tb.HideCursor()
						ui.Render(p0)
					} else {
						tb.HideCursor()
						state = "view"
						tv.updateTable(tbl)
						ui.Render(tbl)
					}
				} else {
					// file exists, so let's prompt to overwrite
					state = "overwrite"
					p0.Text = " Overwrite exising file (Y/N): "
					p0.SetRect(0, 0, tv.visibleCols, 3)
					tb.SetCursor(len(p0.Text)+1, 1)
					ui.Render(p0)
				}

			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width

				tv.updateTable(tbl)
				ui.Render(tbl)

				p0.Text = " Save marked rows to file: " + savePath
				p0.SetRect(0, 0, tv.visibleCols, 3)
				tb.SetCursor(len(p0.Text)+1, 1)
				ui.Render(p0)
			default:
				if e.ID == "<Space>" || (e.ID[0:1] != "<" && e.ID[len(e.ID)-1:] != ">") {
					if e.ID == "<Space>" {
						savePath += " "
					} else {
						savePath += e.ID
					}
					p0.Text = " Save marked rows to file: " + savePath
					tb.SetCursor(len(p0.Text)+1, 1)
					ui.Render(p0)
				}
			}
		} else if state == "save_error" {
			switch e.ID {
			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width

				tv.updateTable(tbl)
				ui.Render(tbl)

				p0.SetRect(0, 0, tv.visibleCols, 3)
				tb.HideCursor()
				ui.Render(p0)
			default:
				// exit modal
				state = "view"
				savePath = ""
				tv.updateTable(tbl)
				ui.Render(tbl)
			}
		} else if state == "overwrite" {
			switch e.ID {
			case "<C-c>", "<Escape>", "N", "n":
				tb.HideCursor()
				state = "view"
				savePath = ""
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "Y", "y":
				tv.saveToFile(savePath)
				tb.HideCursor()
				state = "view"
				savePath = ""
				tv.updateTable(tbl)
				ui.Render(tbl)

			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width

				tv.updateTable(tbl)
				ui.Render(tbl)

				p0.Text = " Overwrite exising file (Y/N): "
				p0.SetRect(0, 0, tv.visibleCols, 3)
				tb.SetCursor(len(p0.Text)+1, 1)
				ui.Render(p0)
			}
		} else if state == "select" {
			switch e.ID {
			case "q", "<Escape>":
				state = "view"
				tv.colSelectMode = false
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "<C-c>":
				return
			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width
				tv.updateTable(tbl)
				p0.SetRect(0, 0, tv.visibleCols, 3)
				ui.Render(tbl)
			case "x", "<Space>", "<Enter>":
				// toggle the column under the cursor, and keep the cursor on it
				// as it moves between the sticky and scrolling groups
				col := tv.colOrder()[tv.activeCol]
				tv.colSticky[col] = !tv.colSticky[col]
				tv.activeCol = tv.posOf(col)
				tv.ensureActiveVisible()
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "j", "<Down>":
				state = "view"
				tv.colSelectMode = false
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "l", "<Right>":
				tv.moveActiveCol(1)
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "h", "<Left>":
				tv.moveActiveCol(-1)
				tv.updateTable(tbl)
				ui.Render(tbl)
			}
		} else {
			switch e.ID {
			case "q", "<Escape>", "<C-c>":
				// quit
				return
			case "?":
				state = "help"
				ui.Render(p1)
			case "<Resize>":
				payload := e.Payload.(ui.Resize)
				tbl.SetRect(0, 0, payload.Width, payload.Height)
				tv.visibleRows = payload.Height
				tv.visibleCols = payload.Width
				tv.updateTable(tbl)
				p0.SetRect(0, 0, tv.visibleCols, 3)
				ui.Render(tbl)
			case "<Space>":
				// down a page
				e := tv.topRow
				i := 0
				for i = 0; e.Next() != nil && i < tv.visibleRows-3; i++ {
					if e.Next() == nil && !tv.txt.IsEOF() {
						// need to load more lines!
						// qfmt.Fprintln(os.Stderr, "Loading more lines")
						l, err := tv.txt.ReadLine()
						if err != nil {
							break
						}
						tv.lines.PushBack(l)
					}
					if e.Next() != nil {
						e = e.Next()
					}
				}

				tv.topRow = e
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "c":
				tv.clearMarked()
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "<Enter>":
				// show the full value of the active cell
				rec := tv.activeRecord()
				if rec == nil || len(tv.colNames) == 0 {
					break
				}
				col := tv.colOrder()[tv.activeCol]
				val := ""
				if col < len(rec.Values) {
					val = rec.Values[col]
				}
				popup = newCellPopup(tv.colNames[col], rec.DataLineNum, val)
				popup.layout(tv.visibleCols, tv.visibleRows)
				state = "cell"
				ui.Render(popup)
			case "e":
				tv.expand = !tv.expand
				tv.ensureActiveVisible()
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "0", "^", "<Home>":
				tv.activeCol = 0
				tv.ensureActiveVisible()
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "$", "<End>":
				tv.activeCol = len(tv.colNames) - 1
				tv.ensureActiveVisible()
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "m":
				// mark row
				e := tv.topRow
				for i := 0; e.Next() != nil && i < tv.activeRow-1; i++ {
					e = e.Next()
				}

				t, _ := e.Value.(*TextRecord)
				t.Flag = !t.Flag

				tv.activeRow++

				maxActiveRow := 0

				for last := tv.topRow; last.Next() != nil && maxActiveRow < tv.visibleRows-3; last = last.Next() {
					maxActiveRow++
				}

				if tv.activeRow > maxActiveRow {
					tv.activeRow = maxActiveRow
					if tv.topRow.Next() != nil {
						tv.topRow = tv.topRow.Next()
					}
				}

				tv.updateTable(tbl)
				ui.Render(tbl)
				for tv.lines.Len() > maxLines {
					tv.lines.Remove(tv.lines.Front())
				}

			case "b":
				// back a page
				e := tv.topRow
				i := 0
				for i = 0; e.Prev() != nil && i < tv.visibleRows-3; i++ {
					if e.Prev() != nil {
						e = e.Prev()
					}
				}

				tv.topRow = e
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "j", "<Down>":
				// down a line
				tv.activeRow++

				maxActiveRow := 0

				for last := tv.topRow; last.Next() != nil && maxActiveRow < tv.visibleRows-3; last = last.Next() {
					maxActiveRow++
				}

				if tv.activeRow > maxActiveRow {
					tv.activeRow = maxActiveRow
					if tv.topRow.Next() != nil {
						tv.topRow = tv.topRow.Next()
					}
				}

				tv.updateTable(tbl)
				ui.Render(tbl)
				for tv.lines.Len() > maxLines {
					tv.lines.Remove(tv.lines.Front())
				}
			case "k", "<Up>":
				// up a line
				tv.activeRow--
				if tv.activeRow < 1 {
					tv.activeRow = 1

					if tv.topRow.Prev() != nil {
						tv.topRow = tv.topRow.Prev()
					}
				}
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "l", "<Right>":
				// right a col
				tv.moveActiveCol(1)
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "h", "<Left>":
				// left a col
				tv.moveActiveCol(-1)
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "x":
				state = "select"
				tv.colSelectMode = true

				tv.updateTable(tbl)
				ui.Render(tbl)
			case "s":
				count := 0
				for e := tv.topRow; e != nil; e = e.Next() {
					t, _ := e.Value.(*TextRecord)
					if t.Flag {
						count++
					}
				}
				if count == 0 {
					p0.Text = " No rows selected "
					state = "save_error"
					tb.HideCursor()
					ui.Render(p0)
				} else {
					state = "save"
					p0.Text = " Save marked rows to file: " + savePath
					tb.SetCursor(len(p0.Text)+1, 1)
					ui.Render(p0)
				}
			case "n":
				// find next match
				if tv.searchQuery == "" {
					break
				}
				found := false
				for el := tv.topRow; !found && el != nil; el = el.Next() {
					line, ok := el.Value.(*TextRecord)
					if !ok || line == nil || line.Values == nil {
						continue
					}
					for i, v := range line.Values {
						if el == tv.topRow && i <= lastMatchCol {
							continue
						}
						if strings.Contains(v, tv.searchQuery) {
							found = true
							tv.activeCol = tv.posOf(i)
							tv.ensureActiveVisible()
							tv.topRow = el
							tv.activeRow = 1
							lastMatchCol = i
							break
						}
					}
					if !found && el.Next() == nil && !tv.txt.IsEOF() {
						l, err := tv.txt.ReadLine()
						if err != nil {
							break
						}
						tv.lines.PushBack(l)
					}
				}
				if found {
					for tv.lines.Len() > maxLines {
						tv.lines.Remove(tv.lines.Front())
					}
				}
				tv.updateTable(tbl)
				ui.Render(tbl)
			case "/":
				p0.Text = " Search: " + query
				tb.SetCursor(len(p0.Text)+1, 1)

				ui.Render(p0)
				state = "search"

			}
		}
	}
}

var defaultStyle ui.Style = ui.NewStyle(ui.ColorWhite, ui.ColorClear)
var activeStyle ui.Style = ui.NewStyle(ui.ColorClear, ui.ColorClear, ui.ModifierBold|ui.ModifierReverse)
var headerStyle ui.Style = ui.NewStyle(ui.ColorClear, ui.ColorClear, ui.ModifierBold|ui.ModifierUnderline)
var markedStyle ui.Style = ui.NewStyle(ui.ColorGreen, ui.ColorClear, ui.ModifierBold|ui.ModifierReverse)

var activeCellStyle = "fg:black,bg:yellow,mod:bold"

// colOverhead is the screen space a column takes beyond its width: the table
// cell is one wider than the column (room for the sticky "*" marker), and
// termui draws a separator after every cell.
const colOverhead = 2

func (tv *TextPager) updateTable(tbl *widgets.Table) {
	order := tv.colOrder()
	shown := tv.layout(order)

	tbl.Rows = make([][]string, tv.visibleRows-2)
	tbl.RowStyles = make(map[int]ui.Style)

	headerVals := make([]string, len(shown))
	widths := make([]int, len(shown))
	colWidths := make([]int, len(shown)) // the column's own width, without clipping

	size := 1
	for k, p := range shown {
		if p < 0 {
			// the gap between the sticky and scrolling columns
			size++
			continue
		}
		i := order[p]
		w := tv.dispWidth(p, order)
		colWidths[k] = w
		widths[k] = support.MaxInt(0, support.MinInt(w+1, tv.visibleCols-size))
		size += w + colOverhead

		marker := " "
		if tv.colSticky[i] {
			marker = "*"
		}
		h := tv.colNames[i]
		if displayWidth(h) > w {
			h = runewidth.Truncate(h, w, "") + "$"
		} else {
			h = runewidth.FillRight(h, w) + marker
		}

		if p == tv.activeCol {
			if tv.colSelectMode {
				r := []rune(h)
				if len(r) >= 3 {
					h = string(r[:len(r)-3]) + "<=" + marker
				}
			} else {
				h = styled(h, "mod:reverse")
			}
		}
		headerVals[k] = h
	}

	tbl.ColumnWidths = widths
	tbl.Rows[0] = headerVals
	tbl.RowStyles[0] = headerStyle
	if tv.colSelectMode {
		tbl.RowStyles[0] = activeStyle
	}

	rowVals := func(line *TextRecord, isActive bool) []string {
		vals := make([]string, len(shown))
		for k, p := range shown {
			if p < 0 {
				continue
			}
			v := ""
			if c := order[p]; c < len(line.Values) {
				v = line.Values[c]
			}
			// trim long values up front; termui adds the ellipsis. Trimming can
			// cut a value inside brackets, so close them again: the extra
			// characters are past the ellipsis and never drawn.
			if r := []rune(v); len(r) > widths[k]+1 {
				v = closeBrackets(string(r[:widths[k]+1]))
			}

			switch {
			case isActive && p == tv.activeCol:
				vals[k] = styled(runewidth.FillRight(v, colWidths[k]), activeCellStyle)
			case tv.searchQuery != "" && strings.Contains(v, tv.searchQuery) && !strings.ContainsAny(v, "[]"):
				vals[k] = strings.ReplaceAll(v, tv.searchQuery, "["+tv.searchQuery+"](fg:yellow,mod:bold)")
			default:
				vals[k] = protectMarkup(v)
			}
		}
		return vals
	}

	e := tv.topRow
	setActive := false
	lastIdx := 1

	for i := 1; e != nil && i < len(tbl.Rows); i++ {
		lastIdx = i
		line, _ := e.Value.(*TextRecord)
		isActive := !tv.colSelectMode && i == tv.activeRow

		tbl.Rows[i] = rowVals(line, isActive)
		if isActive {
			tbl.RowStyles[i] = activeStyle
			setActive = true
		} else if line.Flag {
			tbl.RowStyles[i] = markedStyle
		} else {
			tbl.RowStyles[i] = defaultStyle
		}

		if e.Next() == nil && !tv.txt.IsEOF() {
			// need to load more lines!
			l, err := tv.txt.ReadLine()
			if err != nil {
				break
			}
			tv.lines.PushBack(l)
		}
		e = e.Next()
	}
	if !tv.colSelectMode && !setActive {
		// the active row was past the end of the data: use the last row
		tv.activeRow = lastIdx
		tbl.RowStyles[lastIdx] = activeStyle
		if rec := tv.activeRecord(); rec != nil {
			tbl.Rows[lastIdx] = rowVals(rec, true)
		}
	}
}

// colOrder returns the column indexes in display order: sticky columns first,
// then the rest. activeCol is a position in this list.
func (tv *TextPager) colOrder() []int {
	order := make([]int, 0, len(tv.colNames))
	for i, sticky := range tv.colSticky {
		if sticky {
			order = append(order, i)
		}
	}
	for i, sticky := range tv.colSticky {
		if !sticky {
			order = append(order, i)
		}
	}
	return order
}

// posOf returns the display position of column index col.
func (tv *TextPager) posOf(col int) int {
	for p, c := range tv.colOrder() {
		if c == col {
			return p
		}
	}
	return 0
}

// dispWidth is the width to draw the column at display position p. In expand
// mode only the active column gets its full width.
func (tv *TextPager) dispWidth(p int, order []int) int {
	w := tv.colWidth[order[p]]
	if tv.expand && p != tv.activeCol {
		c := compactWidth
		if tv.minWidth > 0 {
			c = tv.minWidth
		}
		w = support.MinInt(w, c)
	}
	// never wider than the screen
	return support.MaxInt(1, support.MinInt(w, tv.visibleCols-1-colOverhead))
}

// layout returns the display positions to draw, left to right: every sticky
// column, a -1 gap if there are any, then scrolling columns from leftCol until
// the screen is full. The last one may be cut off.
func (tv *TextPager) layout(order []int) []int {
	nSticky := support.BoolSum(tv.colSticky)
	var shown []int
	size := 1
	for p := 0; p < nSticky && size <= tv.visibleCols; p++ {
		shown = append(shown, p)
		size += tv.dispWidth(p, order) + colOverhead
	}
	if nSticky > 0 {
		shown = append(shown, -1)
		size++
	}
	for p := nSticky + tv.leftCol; p < len(order) && size <= tv.visibleCols; p++ {
		shown = append(shown, p)
		size += tv.dispWidth(p, order) + colOverhead
	}
	return shown
}

// moveActiveCol moves the highlighted column by delta, scrolling to keep it
// on screen.
func (tv *TextPager) moveActiveCol(delta int) {
	tv.activeCol += delta
	tv.ensureActiveVisible()
}

// ensureActiveVisible clamps activeCol and leftCol, then scrolls the
// non-sticky columns so the active column is fully on screen when possible.
func (tv *TextPager) ensureActiveVisible() {
	n := len(tv.colNames)
	nSticky := support.BoolSum(tv.colSticky)
	tv.activeCol = support.MaxInt(0, support.MinInt(tv.activeCol, n-1))
	tv.leftCol = support.MaxInt(0, support.MinInt(tv.leftCol, n-nSticky-1))

	p := tv.activeCol - nSticky
	if p < 0 {
		// sticky columns are always on screen
		return
	}
	if p < tv.leftCol {
		tv.leftCol = p
		return
	}

	order := tv.colOrder()
	for tv.leftCol < p {
		size := 1
		for q := 0; q < nSticky; q++ {
			size += tv.dispWidth(q, order) + colOverhead
		}
		if nSticky > 0 {
			size++
		}
		for q := nSticky + tv.leftCol; q <= tv.activeCol; q++ {
			size += tv.dispWidth(q, order) + colOverhead
		}
		if size <= tv.visibleCols {
			break
		}
		tv.leftCol++
	}
}

// activeRecord returns the record on the highlighted row.
func (tv *TextPager) activeRecord() *TextRecord {
	e := tv.topRow
	for i := 1; e != nil && e.Next() != nil && i < tv.activeRow; i++ {
		e = e.Next()
	}
	if e == nil {
		return nil
	}
	rec, _ := e.Value.(*TextRecord)
	return rec
}

// balancedBrackets reports whether every '[' in s has a matching ']'.
func balancedBrackets(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

// closeBrackets appends a ']' for each '[' left open in s, so a value cut
// short can still be wrapped in markup. s is returned as is if a ']' comes
// before its '['.
func closeBrackets(s string) string {
	depth := 0
	for _, r := range s {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
			if depth < 0 {
				return s
			}
		}
	}
	return s + strings.Repeat("]", depth)
}

// styled wraps s in termui style markup. termui's parser copes with nested
// brackets as long as they balance; if they don't, s is returned unstyled.
func styled(s string, style string) string {
	if !balancedBrackets(s) {
		return s
	}
	return "[" + s + "](" + style + ")"
}

// protectMarkup keeps termui from mangling a value that contains brackets
// (its parser drops the closing bracket of a value like "[1,2]") by wrapping
// it in a style that changes nothing.
func protectMarkup(s string) string {
	if !strings.Contains(s, "[") {
		return s
	}
	return styled(s, "_:_")
}

func (tv *TextPager) clearMarked() {
	e := tv.topRow
	for i := 0; e.Next() != nil; i++ {
		t, _ := e.Value.(*TextRecord)
		t.Flag = false
		e = e.Next()
	}
}

func (tv *TextPager) saveToFile(fname string) error {

	f, err := os.Create(fname)
	defer f.Close()
	if err != nil {
		return err
	}

	f.WriteString(tv.txt.HeaderLine())

	e := tv.topRow
	for i := 0; e.Next() != nil; i++ {
		t, _ := e.Value.(*TextRecord)
		if t.Flag {
			f.WriteString(t.RawString)
		}

		e = e.Next()
	}

	return nil
}
