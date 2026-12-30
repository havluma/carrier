package input

import (
	"reflect"
	"strings"
	"testing"
)

func ed(s string, w int) *editor {
	e := newEditor()
	e.w = w
	e.SetValue(s)
	return e
}

func rowTexts(e *editor) []string {
	var out []string
	for _, r := range e.rows() {
		out = append(out, string(e.text[r[0]:r[1]]))
	}
	return out
}

func TestEditorInsertDeleteSelect(t *testing.T) {
	e := ed("hello", 40)
	e.goTo(0, false)
	e.insert("oh ")
	if e.Value() != "oh hello" || e.pos != 3 {
		t.Fatalf("%q %d", e.Value(), e.pos)
	}
	e.goTo(len(e.text), false)
	e.goTo(e.pos-5, true) // select "hello"
	if e.selected() != "hello" {
		t.Fatalf("selected %q", e.selected())
	}
	e.insert("bye")
	if e.Value() != "oh bye" || e.hasSel() {
		t.Fatalf("%q", e.Value())
	}
	e.del(true)
	e.del(false) // at the end: nothing after
	if e.Value() != "oh by" {
		t.Fatalf("%q", e.Value())
	}
	e.goTo(0, false)
	e.del(true) // at the start: nothing before
	if e.Value() != "oh by" {
		t.Fatalf("%q", e.Value())
	}
	e.goTo(0, true) // an empty selection is none
	if e.hasSel() {
		t.Error("selection of nothing")
	}
}

func TestEditorWordJumps(t *testing.T) {
	e := ed("alpha  beta\ngamma", 40)
	e.goTo(0, false)
	var stops []int
	for i := 0; i < 4; i++ {
		e.goTo(e.wordRight(), false)
		stops = append(stops, e.pos)
	}
	if !reflect.DeepEqual(stops, []int{5, 11, 17, 17}) {
		t.Errorf("right: %v", stops)
	}
	stops = nil
	for i := 0; i < 4; i++ {
		e.goTo(e.wordLeft(), false)
		stops = append(stops, e.pos)
	}
	if !reflect.DeepEqual(stops, []int{12, 7, 0, 0}) {
		t.Errorf("left: %v", stops)
	}
}

func TestEditorWrapAtSpacesAndInWords(t *testing.T) {
	e := ed("one two three four", 9)
	if got := rowTexts(e); !reflect.DeepEqual(got, []string{"one two ", "three ", "four"}) {
		t.Errorf("%q", got)
	}
	e = ed("abcdefghijklmnop", 6)
	if got := rowTexts(e); !reflect.DeepEqual(got, []string{"abcdef", "ghijkl", "mnop"}) {
		t.Errorf("%q", got)
	}
	e = ed("a\n\nb", 6)
	if got := rowTexts(e); !reflect.DeepEqual(got, []string{"a", "", "b"}) {
		t.Errorf("%q", got)
	}
	e = ed("日本語日本語", 8) // wide characters count two
	if got := rowTexts(e); !reflect.DeepEqual(got, []string{"日本語日", "本語"}) {
		t.Errorf("%q", got)
	}
	e = ed("", 8)
	if len(e.rows()) != 1 {
		t.Error("an empty box has one row")
	}
}

func TestEditorUpDownKeepsTheColumn(t *testing.T) {
	e := ed("abcdef\nab\nabcdef", 40)
	e.goTo(5, false)
	if !e.vert(1, false) || e.pos != 9 {
		t.Fatalf("down to the short row: pos %d", e.pos)
	}
	if !e.vert(1, false) || e.pos != 15 {
		t.Fatalf("down again keeps column 5: pos %d", e.pos)
	}
	if e.vert(1, false) {
		t.Error("at the last row a plain Down does not move")
	}
	if !e.vert(1, true) || e.pos != len(e.text) || !e.hasSel() {
		t.Errorf("Shift+Down at the last row selects to the end: %d", e.pos)
	}
	e.goTo(2, false)
	if !e.vert(-1, true) || e.pos != 0 {
		t.Errorf("Shift+Up at the first row selects to the start: %d", e.pos)
	}
}

func TestEditorHomeEndOnWrappedRows(t *testing.T) {
	e := ed("one two three four", 9) // rows: "one two ", "three ", "four"
	e.goTo(12, false)                // in "three "
	if e.rowStartEnd(false) != 8 {
		t.Errorf("home: %d", e.rowStartEnd(false))
	}
	if got := e.rowStartEnd(true); got != 13 {
		t.Errorf("end of a soft wrapped row is its last character: %d", got)
	}
	e.goTo(len(e.text), false)
	if e.rowStartEnd(true) != len(e.text) {
		t.Error("end of the last row")
	}
}

func TestEditorCursorRowAtSoftWrap(t *testing.T) {
	e := ed("abcdefgh", 4)
	e.goTo(4, false) // between the rows: it is on the later one
	if r := e.rowOf(e.rows()); r != 1 {
		t.Errorf("row %d", r)
	}
	e.goTo(len(e.text), false)
	if r := e.rowOf(e.rows()); r != 1 {
		t.Errorf("row %d", r)
	}
	if !e.lastRow() || e.firstRow() {
		t.Error("first/last")
	}
}

func TestEditorScrollKeepsTheCursorInSight(t *testing.T) {
	e := ed(strings.Repeat("x\n", 9)+"x", 20) // 10 rows
	rows := e.rows()
	if top := e.scroll(rows, 4); top != 6 {
		t.Errorf("cursor at the end: top %d", top)
	}
	e.goTo(0, false)
	if top := e.scroll(rows, 4); top != 0 {
		t.Errorf("cursor at the start: top %d", top)
	}
	e.goTo(5, false) // row 2
	if top := e.scroll(rows, 4); top != 0 {
		t.Errorf("top %d", top)
	}
}

func TestCleanMakesPastedTextFit(t *testing.T) {
	if got := clean("a\r\nb\rc\td\x1b[31m\x00e\x7f"); got != "a\nb\nc    d[31me" {
		t.Errorf("%q", got)
	}
}

func TestTokenIsTheNameBeforeTheCursor(t *testing.T) {
	e := ed("tell gull-cove.x", 40)
	from, p := e.token()
	if from != 5 || p != "gull-cove.x" {
		t.Errorf("%d %q", from, p)
	}
	e.goTo(7, false)
	if _, p := e.token(); p != "gu" {
		t.Errorf("%q", p)
	}
	e.goTo(5, false)
	if _, p := e.token(); p != "" {
		t.Errorf("%q", p)
	}
}

func BenchmarkRowsLongText(b *testing.B) {
	e := ed(strings.Repeat("word ", 2000), 78)
	for i := 0; i < b.N; i++ {
		e.rows()
	}
}
