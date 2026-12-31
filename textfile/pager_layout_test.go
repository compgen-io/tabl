package textfile

import (
	"container/list"
	"fmt"
	"strings"
	"testing"

	ui "github.com/gizak/termui/v3"
)

func TestPercentileWidth(t *testing.T) {
	est := newWidthEstimator(runeCount)
	// 19 values 3 wide, one 50 wide: 95% is covered by width 3
	for i := 0; i < 19; i++ {
		est.add([]string{"abc"})
	}
	est.add([]string{strings.Repeat("x", 50)})

	if got := est.percentile(0, 95); got != 3 {
		t.Errorf("p95 = %d, want 3", got)
	}
	if got := est.percentile(0, 100); got != 50 {
		t.Errorf("p100 = %d, want 50", got)
	}
	// 96% of 20 values is 19.2 -> 20 values, so the long one counts
	if got := est.percentile(0, 96); got != 50 {
		t.Errorf("p96 = %d, want 50", got)
	}
}

func TestWidthsHeaderAndOpts(t *testing.T) {
	est := newWidthEstimator(runeCount)
	est.add([]string{"a", "bb", "extra"})

	w := est.widths([]string{"long_header", "c"}, widthOpts{pct: 95, headerPad: 3, valuePad: 3})
	// col 0: header 11+3; col 1: value 2+3 > header 1+3; col 2 has no header
	want := []int{14, 5, 8}
	if fmt.Sprint(w) != fmt.Sprint(want) {
		t.Errorf("widths = %v, want %v", w, want)
	}

	w = est.widths([]string{"long_header", "c"}, widthOpts{pct: 95, minWidth: 6, maxWidth: 10})
	want = []int{10, 6, 6}
	if fmt.Sprint(w) != fmt.Sprint(want) {
		t.Errorf("min/max widths = %v, want %v", w, want)
	}
}

func TestDisplayWidthCountsWideRunes(t *testing.T) {
	est := newWidthEstimator(displayWidth)
	est.add([]string{"日本"})
	if got := est.percentile(0, 100); got != 4 {
		t.Errorf("width of 日本 = %d, want 4", got)
	}
}

// parsed renders markup the way termui's table does and returns the text.
func parsed(s string) string {
	var b strings.Builder
	for _, c := range ui.ParseStyles(s, ui.NewStyle(ui.ColorWhite)) {
		b.WriteRune(c.Rune)
	}
	return b.String()
}

func TestProtectMarkup(t *testing.T) {
	for _, v := range []string{"plain", "[1,2]", `{"a":[1,[2,3]]}`, "x[0]", "a]b"} {
		if got := parsed(protectMarkup(v)); got != v {
			t.Errorf("protectMarkup(%q) renders as %q", v, got)
		}
	}
	// a value cut inside brackets keeps every visible character
	if got := parsed(protectMarkup(closeBrackets(`{"v":[1,2`))); got != `{"v":[1,2]` {
		t.Errorf("cut value renders as %q", got)
	}
	if got := parsed(styled("[1]", activeCellStyle)); got != "[1]" {
		t.Errorf("styled([1]) renders as %q", got)
	}
}

func TestWrapLines(t *testing.T) {
	got := wrapLines([]string{"abcdefgh", "", "ab"}, 3)
	want := []string{"abc", "def", "gh", "", "ab"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("wrapLines = %q, want %q", got, want)
	}
}

func TestPopupLinesJSON(t *testing.T) {
	got := popupLines(`{"a":[1,2]}`)
	if len(got) < 3 || got[0] != "{" {
		t.Errorf("JSON was not pretty-printed: %q", got)
	}
	if got := popupLines("not [json"); len(got) != 1 || got[0] != "not [json" {
		t.Errorf("plain value changed: %q", got)
	}
	if got := popupLines(""); got[0] != "(empty)" {
		t.Errorf("empty value = %q", got)
	}
}

func TestPopupLayoutScroll(t *testing.T) {
	p := newCellPopup("col", 3, strings.Repeat("x", 5000))
	p.layout(80, 24)
	r := p.GetRect()
	if r.Dx() > 80 || r.Dy() > 22 {
		t.Fatalf("popup %v does not fit 80x24", r)
	}
	if len(p.lines) <= p.pageSize() {
		t.Fatalf("expected a scrollable popup, %d lines, page %d", len(p.lines), p.pageSize())
	}
	p.scroll(1 << 20)
	if p.offset != len(p.lines)-p.pageSize() {
		t.Errorf("scroll to end: offset %d", p.offset)
	}
	p.scroll(-1 << 20)
	if p.offset != 0 {
		t.Errorf("scroll to start: offset %d", p.offset)
	}
	if !strings.Contains(p.Title, "col (row 3)") {
		t.Errorf("title = %q", p.Title)
	}
}

// testPager builds a pager with the given column widths, without a file.
func testPager(widths []int, screen int) *TextPager {
	tv := NewTextPager(nil)
	tv.colWidth = widths
	tv.colNames = make([]string, len(widths))
	for i := range widths {
		tv.colNames[i] = fmt.Sprintf("c%d", i+1)
	}
	tv.colSticky = make([]bool, len(widths))
	tv.visibleCols = screen
	tv.visibleRows = 10
	tv.lines = list.New()
	return tv
}

func TestActiveColumnScrolls(t *testing.T) {
	// 10 columns of 19 (+2 each, see colOverhead) on a 64 wide screen: 3 fit
	tv := testPager([]int{19, 19, 19, 19, 19, 19, 19, 19, 19, 19}, 64)

	tv.moveActiveCol(2)
	if tv.leftCol != 0 {
		t.Errorf("col 3 is on screen, leftCol = %d", tv.leftCol)
	}
	tv.moveActiveCol(1)
	if tv.leftCol != 1 {
		t.Errorf("col 4 needs one column scrolled, leftCol = %d", tv.leftCol)
	}
	tv.moveActiveCol(-3)
	if tv.leftCol != 0 || tv.activeCol != 0 {
		t.Errorf("back to col 1: leftCol %d activeCol %d", tv.leftCol, tv.activeCol)
	}
	tv.moveActiveCol(100)
	if tv.activeCol != 9 {
		t.Errorf("clamped activeCol = %d", tv.activeCol)
	}
	if shown := tv.layout(tv.colOrder()); shown[len(shown)-1] != 9 {
		t.Errorf("last column not shown: %v", shown)
	}
}

func TestExpandMode(t *testing.T) {
	tv := testPager([]int{40, 40, 40, 40}, 80)
	tv.expand = true
	tv.activeCol = 1
	order := tv.colOrder()
	if w := tv.dispWidth(0, order); w != compactWidth {
		t.Errorf("inactive width = %d, want %d", w, compactWidth)
	}
	if w := tv.dispWidth(1, order); w != 40 {
		t.Errorf("active width = %d, want 40", w)
	}
	// 1 + 10+2 + 40+2 + 10+2 + 10+2 = 79: everything fits
	if shown := tv.layout(order); len(shown) != 4 {
		t.Errorf("expand mode shows %v, want all 4", shown)
	}
	// a column wider than the screen is capped
	tv.colWidth[1] = 500
	if w := tv.dispWidth(1, order); w != 77 {
		t.Errorf("capped width = %d, want 77", w)
	}
}

func TestStickyOrderFollowsColumn(t *testing.T) {
	tv := testPager([]int{5, 5, 5, 5}, 80)
	tv.activeCol = 2
	col := tv.colOrder()[tv.activeCol]
	tv.colSticky[col] = true
	tv.activeCol = tv.posOf(col)
	if tv.activeCol != 0 || tv.colOrder()[0] != 2 {
		t.Errorf("sticky column should move to the front: activeCol %d order %v", tv.activeCol, tv.colOrder())
	}
	shown := tv.layout(tv.colOrder())
	if fmt.Sprint(shown) != "[0 -1 1 2 3]" {
		t.Errorf("layout with a sticky column = %v", shown)
	}
}
