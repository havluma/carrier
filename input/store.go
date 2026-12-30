package input

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// Saved is what is kept of a box between runs: the text, the cursor and the drafts.
type Saved struct {
	Box    string   `json:"box"`
	Pos    int      `json:"pos"`
	Drafts []string `json:"drafts"`
}

// Equal says whether two Saved are the same (to save only what changed).
func (s Saved) Equal(o Saved) bool {
	return s.Box == o.Box && s.Pos == o.Pos && slices.Equal(s.Drafts, o.Drafts)
}

// Saved is the box's text, cursor and drafts, for Save.
func (b *Box) Saved() Saved {
	return Saved{Box: b.ed.Value(), Pos: b.ed.pos, Drafts: append([]string(nil), b.drafts...)}
}

// Restore brings back what Saved gave.
func (b *Box) Restore(s Saved) {
	b.drafts = append([]string(nil), s.Drafts...)
	if over := len(b.drafts) - maxDrafts; over > 0 {
		b.drafts = b.drafts[over:]
	}
	b.ed.SetValue(clean(s.Box))
	b.ed.goTo(s.Pos, false)
	b.forget()
	b.cyc, b.histAt, b.draft = nil, len(b.hist), ""
}

// Save writes s to path (a temporary file, then a rename, so a crash never
// leaves half a file). The file is private to the user.
func Save(path string, s Saved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads what Save wrote; ok is false when there is no (good) file.
func Load(path string) (s Saved, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return Saved{}, false
	}
	return s, true
}
