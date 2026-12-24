package flingsend

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Each send has its own file under sends/, one line added per file sent or
// taken back: nothing written before is touched again, so no receipt is lost
// when the program dies or another window is at work.

type head struct {
	At     time.Time `json:"at"`
	Conn   string    `json:"conn"`
	Folder string    `json:"folder"`
	Name   string    `json:"name"`
}

type line struct {
	Head     *head `json:"head,omitempty"`
	Item     *Item `json:"item,omitempty"`
	Recalled *int  `json:"recalled,omitempty"`
}

type sent struct {
	id string
	head
	items    []Item
	recalled []bool
}

// left counts what can still be taken back.
func (s sent) left() (n int) {
	for i, it := range s.items {
		if it.Receipt != "" && !s.recalled[i] {
			n++
		}
	}
	return n
}

// view is what the window shows: counts and problems, not every file.
func (s sent) view() map[string]any {
	ok, noReceipt, problems := 0, 0, []Item{}
	for _, it := range s.items {
		switch {
		case it.Error != "":
			if len(problems) < 100 {
				problems = append(problems, Item{Local: it.Local, Error: it.Error, Unsure: it.Unsure})
			}
		default:
			ok++
			if it.Receipt == "" {
				noReceipt++
			}
		}
	}
	return map[string]any{"id": s.id, "at": s.At, "conn": s.Conn, "folder": s.Folder, "name": s.Name,
		"sent": ok, "left": s.left(), "noReceipt": noReceipt > 0, "problems": problems}
}

func (a *App) file(id string) string { return filepath.Join(a.Dir, "sends", filepath.Base(id)+".jsonl") }

func (a *App) append(id string, l line) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(a.Dir, "sends"), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(a.file(id), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (a *App) load(id string) (sent, bool) {
	s := sent{id: id}
	if id == "" {
		return s, false
	}
	f, err := os.Open(a.file(id))
	if err != nil {
		return s, false
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var l line
		if json.Unmarshal(lines.Bytes(), &l) != nil {
			continue // a line cut off by a crash
		}
		switch {
		case l.Head != nil:
			s.head = *l.Head
		case l.Item != nil:
			s.items, s.recalled = append(s.items, *l.Item), append(s.recalled, false)
		case l.Recalled != nil && *l.Recalled >= 0 && *l.Recalled < len(s.recalled):
			s.recalled[*l.Recalled] = true
		}
	}
	return s, true
}

// history lists the last 50 sends, newest first.
func (a *App) history() []map[string]any {
	files, _ := filepath.Glob(filepath.Join(a.Dir, "sends", "*.jsonl"))
	var all []sent
	for _, f := range files {
		if s, ok := a.load(strings.TrimSuffix(filepath.Base(f), ".jsonl")); ok {
			all = append(all, s)
		}
	}
	slices.SortFunc(all, func(x, y sent) int { return y.At.Compare(x.At) })
	out := []map[string]any{}
	for _, s := range all[:min(len(all), 50)] {
		out = append(out, s.view())
	}
	return out
}
