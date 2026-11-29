package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/ui/query"
)

// cycle is where tab is going round the values of a term: the filter as
// typed before tab filled in the first value, and the value it is on now
type cycle struct {
	base string
	at   int
}

// parsed is the filter, read
func (l fileList) parsed() query.Query { return query.Parse(l.filter.Value()) }

// shownDir is the directory f was deleted from, written as the list shows
// it, with ~ for the home directory
func (l fileList) shownDir(f File) string {
	dir := filepath.Dir(f.OriginalPath)
	if l.home != "" && (dir == l.home || strings.HasPrefix(dir, l.home+string(filepath.Separator))) {
		return "~" + dir[len(l.home):]
	}
	return dir
}

// item is what the terms of the filter look at in f
func (l fileList) item(f File) query.Item {
	it := query.Item{Name: f.Name, Dir: filepath.Dir(f.OriginalPath), Shown: l.shownDir(f), Age: now().Sub(f.DeletedAt)}
	if l.sizeOf != nil {
		it.Size, it.SizeKnown = l.sizeOf(f)
	}
	return it
}

// matchesQuery reports whether f is shown under q: its words in the name
// or the directory it was deleted from (in the picker, their letters in
// order), and its terms holding. A file the delete confirmation asks about
// stays whatever q says, so that what it deletes can be seen.
func (l fileList) matchesQuery(f File, q query.Query) bool {
	if slices.Contains(l.pinned, f) {
		return true
	}
	if l.scoped && !l.here(f) {
		return false
	}
	if q.Empty() {
		return true
	}
	if w := q.Text(); w != "" {
		if l.view == viewPicker {
			if _, ok := pickScore(f, w); !ok {
				return false
			}
		} else if !strings.Contains(strings.ToLower(f.Name), w) &&
			!strings.Contains(strings.ToLower(filepath.Dir(f.OriginalPath)), w) {
			return false
		}
	}
	return q.MatchTerms(l.item(f))
}

// filterAtEnd says the cursor is after the whole filter: what is completed
// is what it ends with, so nothing is offered from the middle of it
func (l fileList) filterAtEnd() bool {
	return l.filter.Position() == utf8.RuneCountInString(l.filter.Value())
}

// candidates are the values the last word of filter, a name: or from:
// term, may be completed to, from the files the rest of it leaves, so that
// a value never leaves no files
func (l fileList) candidates(filter string) (head string, cands []string) {
	word := query.LastWord(filter)
	key, _, ok := query.ValueTerm(word)
	if !ok {
		return "", nil
	}
	rest := query.Parse(filter[:len(filter)-len(word)])
	var values []string
	for _, f := range l.files {
		if !l.matchesQuery(f, rest) {
			continue
		}
		if key == query.FromKey {
			values = append(values, l.shownDir(f))
		} else if w := strings.Fields(f.Name); len(w) > 0 {
			values = append(values, w[0])
		}
	}
	return query.Candidates(filter, values)
}

// cycled are the values tab is going round, while it still is: the filter
// is still what tab left, and that value is still among them
func (l fileList) cycled() (head string, cands []string, ok bool) {
	c := l.cyc
	if c == nil {
		return "", nil, false
	}
	head, cands = l.candidates(c.base)
	if c.at >= len(cands) || l.filter.Value() != head+cands[c.at] {
		return "", nil, false
	}
	return head, cands, true
}

// complete fills in what the ghost offers: the rest of a key, a value, and
// on the next tab the next value
func (l *fileList) complete() {
	if !l.filterAtEnd() {
		return
	}
	set := func(s string) {
		l.filter.SetValue(s)
		l.filter.CursorEnd()
	}
	value := l.filter.Value()
	if rest := query.KeyRest(value); rest != "" {
		set(value + rest)
		return
	}
	if head, cands, ok := l.cycled(); ok {
		l.cyc.at = (l.cyc.at + 1) % len(cands)
		set(head + cands[l.cyc.at])
		return
	}
	l.cyc = nil
	if head, cands := l.candidates(value); len(cands) > 0 {
		l.cyc = &cycle{base: value, at: 0}
		set(head + cands[0])
	}
}

// ghost is what shows faint after the cursor while typing at the end of the
// filter: the keys while it is empty, then what tab would fill in, and
// which of the values it is on. A bound has no values, so there it says how
// to write one.
func (l fileList) ghost() string {
	if !l.filtering || !l.filterAtEnd() {
		return ""
	}
	value := l.filter.Value()
	if value == "" {
		return strings.Join(query.Keys, " ")
	}
	if rest := query.KeyRest(value); rest != "" {
		return rest
	}
	if hint := query.BoundHint(query.LastWord(value)); hint != "" {
		return hint
	}
	count := func(i, n int) string {
		if n < 2 {
			return ""
		}
		return fmt.Sprintf(" (%d/%d)", i+1, n)
	}
	if _, cands, ok := l.cycled(); ok {
		return count(l.cyc.at, len(cands))
	}
	_, cands := l.candidates(value)
	if len(cands) == 0 {
		return ""
	}
	_, typed, _ := query.ValueTerm(query.LastWord(value))
	first := []rune(cands[0])
	return string(first[min(utf8.RuneCountInString(typed), len(first)):]) + count(0, len(cands))
}

// filterView is the filter line: the prompt, what was typed with the key of
// each term set apart, and while typing the cursor and the ghost after it.
// It is drawn here rather than by the text input, which can do neither.
func (m Model) filterView() string {
	in := m.list.filter
	styles := in.Styles()
	st := styles.Blurred
	if in.Focused() {
		st = styles.Focused
	}
	text := st.Text.Inline(true)
	key := text.Foreground(m.palette.FilterPrompt.Of(m.isDark))
	cursor := lipgloss.NewStyle().Foreground(styles.Cursor.Color).Inline(true).Reverse(true)
	ghostStyle := m.fg(m.palette.Description).Inline(true)

	value := []rune(in.Value())
	pos := min(in.Position(), len(value))
	// which runes are the key of a term
	isKey := make([]bool, len(value))
	for start := 0; start < len(value); {
		end := start
		for end < len(value) && value[end] != ' ' {
			end++
		}
		if k, ok := query.IsKey(string(value[start:end])); ok {
			for i := range utf8.RuneCountInString(k) {
				isKey[start+i] = true
			}
		}
		start = end + 1
	}
	prompt := st.Prompt.Render(in.Prompt)
	// the start of what was typed gives way when the cursor would be past
	// the right edge
	from := 0
	for from < pos && 1+ansi.StringWidth(prompt)+ansi.StringWidth(string(value[from:pos]))+1 > m.width {
		from++
	}

	var b strings.Builder
	b.WriteString(" " + prompt)
	for i := from; i < len(value); i++ {
		s := text
		switch {
		case in.Focused() && i == pos:
			s = cursor
		case isKey[i]:
			s = key
		}
		b.WriteString(s.Render(string(value[i])))
	}
	if in.Focused() && pos == len(value) {
		ghost := []rune(m.list.ghost())
		if len(ghost) == 0 {
			b.WriteString(cursor.Render(" "))
		} else {
			b.WriteString(cursor.Render(string(ghost[0])) + ghostStyle.Render(string(ghost[1:])))
		}
	}
	return ansi.Truncate(b.String(), m.width, "")
}
