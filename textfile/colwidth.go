package textfile

import (
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// DefaultWidthPercentile is the share of a column's values that should fit in
// the column without being truncated. Sizing to a percentile rather than the
// widest value keeps one very long cell from blowing out a whole column.
const DefaultWidthPercentile = 95

// widthBucketCap bounds the per-column histogram: anything wider than this is
// counted as this wide. It is far wider than any terminal, so it never changes
// a width that could actually be shown.
const widthBucketCap = 1 << 16

// runeCount measures a value in runes (what fmt's %-Ns padding counts).
func runeCount(s string) int { return utf8.RuneCountInString(s) }

// displayWidth measures a value in terminal cells (what termui draws with), so
// wide East Asian characters count as two.
func displayWidth(s string) int { return runewidth.StringWidth(s) }

// widthEstimator keeps a histogram of the widths of every value seen in each
// column, so a column's width can be set from a percentile of its values.
type widthEstimator struct {
	measure func(string) int
	counts  [][]int // counts[col][width] = number of values that wide
	totals  []int
}

func newWidthEstimator(measure func(string) int) *widthEstimator {
	return &widthEstimator{measure: measure}
}

// add records the widths of one row's values.
func (we *widthEstimator) add(vals []string) {
	for len(we.counts) < len(vals) {
		we.counts = append(we.counts, nil)
		we.totals = append(we.totals, 0)
	}
	for j, v := range vals {
		w := we.measure(v)
		if w > widthBucketCap {
			w = widthBucketCap
		}
		for len(we.counts[j]) <= w {
			we.counts[j] = append(we.counts[j], 0)
		}
		we.counts[j][w]++
		we.totals[j]++
	}
}

// percentile returns the smallest width that covers at least pct percent of
// the values seen in column j (pct >= 100 gives the widest value).
func (we *widthEstimator) percentile(j int, pct int) int {
	if j >= len(we.totals) || we.totals[j] == 0 {
		return 0
	}
	if pct > 100 {
		pct = 100
	}
	if pct < 1 {
		pct = 1
	}
	// ceil(pct% of total), so 95% of 10 values is 10 values, not 9
	target := (pct*we.totals[j] + 99) / 100
	seen := 0
	for w, c := range we.counts[j] {
		seen += c
		if seen >= target {
			return w
		}
	}
	return len(we.counts[j]) - 1
}

// widthOpts controls how column widths are derived from the estimator.
type widthOpts struct {
	pct       int // percent of values that must fit
	minWidth  int // 0 = no minimum
	maxWidth  int // 0 = no maximum
	headerPad int // added to the header's width
	valuePad  int // added to the percentile value width
}

// widths returns one width per column: at least one per header name, and one
// per column seen in the data. The header always fits (plus headerPad), so a
// column is never narrower than its name, unless maxWidth says otherwise.
func (we *widthEstimator) widths(header []string, o widthOpts) []int {
	n := len(header)
	if len(we.totals) > n {
		n = len(we.totals)
	}
	out := make([]int, n)
	for j := range out {
		w := o.minWidth
		if j < len(header) {
			w = max(w, we.measure(header[j])+o.headerPad)
		}
		if j < len(we.totals) && we.totals[j] > 0 {
			w = max(w, we.percentile(j, o.pct)+o.valuePad)
		}
		if o.maxWidth > 0 {
			w = min(w, o.maxWidth)
		}
		out[j] = w
	}
	return out
}
