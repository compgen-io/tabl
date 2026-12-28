package textfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPagerInitialByteBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.tsv")
	if err := os.WriteFile(path, []byte("name\nwide\nsecond\n"), 0600); err != nil {
		t.Fatal(err)
	}
	txt := NewTabFile(path)
	defer txt.Close()
	p := NewTextPager(txt).WithBufferBytes(1)
	p.load()
	if p.lines.Len() != 1 || p.topRow.Value.(*TextRecord).Values[0] != "wide" {
		t.Fatal("initial width estimation must stop after the oversized first row")
	}
	next, err := txt.ReadLine()
	if err != nil || next.Values[0] != "second" {
		t.Fatalf("next row unavailable: %v, %v", next, err)
	}
}

func TestPagerBufferBytes(t *testing.T) {
	p := NewTextPager(nil).WithBufferBytes(10)
	for _, size := range []int{5, 3, 7} {
		p.appendLine(&TextRecord{ByteSize: size})
	}
	p.topRow = p.lines.Back()
	p.trimHistory()
	if p.lines.Len() != 2 || p.bufferBytes != 10 || p.topRow.Prev() != p.lines.Front() {
		t.Fatal("expected to retain exactly the newest ten bytes")
	}

	// Lookahead can exceed the budget, but must not detach the current row.
	p.appendLine(&TextRecord{ByteSize: 20})
	p.trimHistory()
	if p.lines.Front() != p.topRow || p.topRow.Next() == nil || p.bufferBytes != 27 {
		t.Fatal("lost current row or unread lookahead")
	}
	p.topRow = p.topRow.Next()
	p.trimHistory()
	if p.lines.Len() != 1 || p.bufferBytes != 20 || p.lines.Front() != p.topRow {
		t.Fatal("an oversized row must remain visible")
	}
}

func TestPagerBufferLimitModes(t *testing.T) {
	p := NewTextPager(nil).WithBufferBytes(maxLines + 1)
	for i := 0; i <= maxLines; i++ {
		p.appendLine(&TextRecord{ByteSize: 1})
	}
	p.topRow = p.lines.Back()
	p.trimHistory()
	if p.lines.Len() != maxLines+1 {
		t.Fatal("line limit should not apply in byte mode")
	}
	p.WithBufferBytes(0).trimHistory()
	if p.lines.Len() != maxLines || p.bufferBytes != maxLines {
		t.Fatal("zero budget should restore the default line limit")
	}
}
