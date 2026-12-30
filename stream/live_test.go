package stream

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/width"
)

func TestLiveBlockIsSmallAndOneRowEach(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.Local)
	r := Renderer{W: 50}
	l := Live{Sp: Helper, Name: "stream-look", What: "The look of the console stream.\nsecond line is not shown",
		Step: strings.Repeat("running the tests of the deck package ", 20), Since: now.Add(-12 * time.Minute)}
	rows := r.Live(l, now, "⠋")
	if len(rows) < 3 || len(rows) > 1+LiveWhatRows+LiveStepRows {
		t.Fatalf("rows = %d: %q", len(rows), rows)
	}
	for _, row := range rows {
		if width.String(row) > 49 || strings.Contains(row, "\n") {
			t.Errorf("row too wide or broken: %q", row)
		}
		if !strings.Contains(row, Bar) {
			t.Errorf("a row without the bar: %q", row)
		}
	}
	if !strings.Contains(rows[0], "stream-look") || !strings.Contains(rows[0], "running 12m") || !strings.Contains(rows[0], "⠋") {
		t.Errorf("head = %q", rows[0])
	}
	if strings.Contains(strings.Join(rows, ""), "second line") {
		t.Error("only the first line of what it is is shown")
	}
	if !strings.Contains(strings.Join(rows, "\n"), "now: running the tests") {
		t.Errorf("no latest step: %q", rows)
	}
}

func TestLiveWithNothingToSayIsTheHeadOnly(t *testing.T) {
	r := Renderer{W: 60}
	if rows := r.Live(Live{Sp: Peer, Name: "Gullcove"}, time.Now(), ""); len(rows) != 1 {
		t.Errorf("rows = %q", rows)
	}
	// the same step, the same rows: nothing to draw again
	a := r.Live(Live{Sp: Peer, Name: "G", Step: "x"}, time.Now(), "")
	b := r.Live(Live{Sp: Peer, Name: "G", Step: "x"}, time.Now(), "")
	if strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Error("a live block with no change draws differently")
	}
}

func TestFoldIsOneRow(t *testing.T) {
	r := Renderer{W: 60}
	row := r.Fold(Helper, "stream-look", true, 14*time.Minute, "merged #131, #127\nand more")
	if strings.Contains(row, "\n") || width.String(row) > 59 {
		t.Errorf("fold = %q", row)
	}
	for _, want := range []string{"stream-look", "✓", "14m", "merged #131, #127"} {
		if !strings.Contains(row, want) {
			t.Errorf("fold lacks %q: %q", want, row)
		}
	}
	if strings.Contains(row, "and more") {
		t.Error("a fold says the first line of the result only")
	}
	bad := r.Fold(Peer, "Gullcove", false, 0, strings.Repeat("long ", 40))
	if !strings.Contains(bad, "✗") || width.String(bad) > 59 || strings.Contains(bad, "…") {
		t.Errorf("fold = %q", bad)
	}
}

func TestAgo(t *testing.T) {
	for d, want := range map[time.Duration]string{
		5 * time.Second: "5s", 90 * time.Second: "1m", 12 * time.Minute: "12m", 3*time.Hour + 5*time.Minute: "3h 05m", -time.Second: "0s",
	} {
		if got := Ago(d); got != want {
			t.Errorf("Ago(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestHorizonFitsOneRow(t *testing.T) {
	strip := func(s string) string { return strings.NewReplacer("\x1b[2m", "", "\x1b[0m", "").Replace(s) }
	parts := []string{"running: 2 deckhands (stream-look, wash)", "", "tide: Thu 14:00 (a new maren)", "1 waits for you"}
	if got := strip(Horizon(parts, 100)); got != "running: 2 deckhands (stream-look, wash) · tide: Thu 14:00 (a new maren) · 1 waits for you" {
		t.Errorf("wide = %q", got)
	}
	// a part that does not fit goes whole, a later short one may still fit
	got := strip(Horizon(parts, 62))
	if got != "running: 2 deckhands (stream-look, wash) · 1 waits for you" {
		t.Errorf("narrow = %q", got)
	}
	for _, w := range []int{10, 30, 62, 100} {
		if h := Horizon(parts, w); width.String(h) > w {
			t.Errorf("width %d: %q", w, h)
		}
	}
	if got := strip(Horizon([]string{"running: three islands and a deckhand named very-long"}, 20)); width.String(got) != 20 || strings.Contains(got, "…") {
		t.Errorf("the first part alone is cut to the row: %q", got)
	}
	if Horizon([]string{"", " "}, 80) != "" {
		t.Error("nothing to say, no line")
	}
}
