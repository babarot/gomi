// Package query reads the filter of the TUI: words, matched as the list
// matches them, and key:value terms that look at one thing only: name:,
// from:, size: and deleted:. It follows the filter of babarot/gist.
package query

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The keys, with their colon.
const (
	NameKey    = "name:"
	FromKey    = "from:"
	SizeKey    = "size:"
	DeletedKey = "deleted:"
)

// Keys are the keys, in the order the filter offers them.
var Keys = []string{NameKey, FromKey, SizeKey, DeletedKey}

// Query is the parsed filter, lower-cased.
type Query struct {
	// Words are what has no key; the list matches them as it always has.
	Words []string
	// Name and From are parts of a file's name and of the directory it was
	// deleted from. Several of one key match any of them.
	Name, From []string
	// Size are bounds on a file's size in bytes, and Deleted on how long
	// ago it was deleted, in nanoseconds. All of them must hold, so that
	// two make a range.
	Size, Deleted []Bound
}

// Bound is a bound on a number, such as >10GB.
type Bound struct {
	// Op is >, >=, < or <=.
	Op    string
	Value float64
}

func (b Bound) holds(n float64) bool {
	switch b.Op {
	case ">":
		return n > b.Value
	case ">=":
		return n >= b.Value
	case "<":
		return n < b.Value
	}
	return n <= b.Value
}

// boundKey is a key that takes a bound: what its units are worth, and what
// the ghost says at each step of typing one. Without "" among the units, a
// number needs a unit. A size or an age is never exact, so a bound always
// needs an operator.
type boundKey struct {
	units                        map[string]float64
	start, number, unit, invalid string
}

const day = 24 * time.Hour

// boundKeys are the keys that take a bound. Sizes are of 1024, as the list
// shows them, and ages of 30 and 365 days.
var boundKeys = map[string]boundKey{
	SizeKey: {
		units: map[string]float64{
			"": 1, "b": 1, "k": 1 << 10, "kb": 1 << 10, "m": 1 << 20, "mb": 1 << 20,
			"g": 1 << 30, "gb": 1 << 30, "t": 1 << 40, "tb": 1 << 40,
		},
		start:   ">10GB, <1MB, also >= and <=",
		number:  "10GB",
		unit:    " bytes, or KB, MB, GB, TB",
		invalid: "  not a size: try size:>10GB",
	},
	DeletedKey: {
		units: map[string]float64{
			"m": float64(time.Minute), "h": float64(time.Hour), "d": float64(day), "w": float64(7 * day),
			"mo": float64(30 * day), "y": float64(365 * day),
		},
		start:   "<7d within 7 days, >1y over a year ago",
		number:  "7d",
		unit:    " m, h, d, w, mo or y",
		invalid: "  not an age: try deleted:<7d",
	},
}

// boundTerm is a value of a key that takes a bound, lower-cased: an
// operator, a number and a unit.
var boundTerm = regexp.MustCompile(`^(>=|<=|>|<)?(\d+\.?\d*|\.\d+)([a-z]*)$`)

// parseBound reads a value of k. typing says it is not whole yet, so it is
// still being typed; with neither ok nor typing, it is wrong.
func (k boundKey) parseBound(v string) (b Bound, ok, typing bool) {
	if v == "" || isOp(v) {
		return Bound{}, false, true
	}
	m := boundTerm.FindStringSubmatch(v)
	if m == nil || m[1] == "" {
		return Bound{}, false, false
	}
	unit, known := k.units[m[3]]
	if !known {
		return Bound{}, false, m[3] == ""
	}
	n, err := strconv.ParseFloat(m[2], 64)
	if err != nil {
		return Bound{}, false, false
	}
	return Bound{m[1], n * unit}, true, false
}

func isOp(v string) bool { return v == ">" || v == "<" || v == ">=" || v == "<=" }

// Parse reads a filter. A word with an unknown key, such as a path with a
// colon in it, is a plain word; a known key with nothing after it is
// nothing. A bound that cannot be read is a plain word too, which leaves no
// files rather than all of them.
func Parse(s string) Query {
	var q Query
	fields := map[string]*[]string{NameKey: &q.Name, FromKey: &q.From}
	bounds := map[string]*[]Bound{SizeKey: &q.Size, DeletedKey: &q.Deleted}
	for w := range strings.FieldsSeq(strings.ToLower(s)) {
		if key, v, ok := strings.Cut(w, ":"); ok {
			key += ":"
			if k, known := boundKeys[key]; known {
				b, ok, typing := k.parseBound(v)
				if ok {
					*bounds[key] = append(*bounds[key], b)
				}
				if ok || typing {
					continue
				}
			}
			if dst, known := fields[key]; known {
				if v != "" {
					*dst = append(*dst, v)
				}
				continue
			}
		}
		q.Words = append(q.Words, w)
	}
	return q
}

// Empty says the query narrows nothing.
func (q Query) Empty() bool {
	return len(q.Words)+len(q.Name)+len(q.From)+len(q.Size)+len(q.Deleted) == 0
}

// Text is the words, joined by a space, as the list matches them.
func (q Query) Text() string { return strings.Join(q.Words, " ") }

// Item is what the terms look at in a file.
type Item struct {
	Name string
	// Dir is the directory the file was deleted from, and Shown the same
	// written as the list shows it, with ~ for the home directory.
	Dir, Shown string
	// Size is the size of the file's contents, when SizeKnown.
	Size      int64
	SizeKnown bool
	// Age is how long ago the file was deleted.
	Age time.Duration
}

// MatchTerms says whether the key:value terms of q hold for it. A size not
// known yet holds: the file stays until its size says otherwise.
func (q Query) MatchTerms(it Item) bool {
	name := strings.ToLower(it.Name)
	if len(q.Name) > 0 && !slices.ContainsFunc(q.Name, func(v string) bool { return strings.Contains(name, v) }) {
		return false
	}
	if len(q.From) > 0 {
		dir, shown := strings.ToLower(it.Dir), strings.ToLower(it.Shown)
		if !slices.ContainsFunc(q.From, func(v string) bool { return strings.Contains(shown, v) || strings.Contains(dir, v) }) {
			return false
		}
	}
	if !allHold(q.Deleted, float64(it.Age)) {
		return false
	}
	if it.SizeKnown && !allHold(q.Size, float64(it.Size)) {
		return false
	}
	return true
}

func allHold(bounds []Bound, n float64) bool {
	return !slices.ContainsFunc(bounds, func(b Bound) bool { return !b.holds(n) })
}

// BoundHint says how to go on with word, a term with a bound being typed,
// or why it cannot be read; "" for any other word and one with nothing to
// add. What it shows is an example, not a value to fill in.
func BoundHint(word string) string {
	key, v, found := strings.Cut(strings.ToLower(word), ":")
	k, known := boundKeys[key+":"]
	if !found || !known {
		return ""
	}
	_, ok, typing := k.parseBound(v)
	switch {
	case v == "":
		return k.start
	case isOp(v):
		return k.number
	case !ok && !typing:
		return k.invalid
	}
	if c := v[len(v)-1]; c == '.' || c >= '0' && c <= '9' {
		return k.unit
	}
	return ""
}

// LastWord is the word query ends with, "" after a space.
func LastWord(query string) string {
	i := strings.LastIndexFunc(query, unicode.IsSpace)
	if i < 0 {
		return query
	}
	_, n := utf8.DecodeRuneInString(query[i:])
	return query[i+n:]
}

// KeyRest is what is left to type of the key the last word of query
// starts, with its colon, once that word has two letters and fits one key
// only. A file name often starts like a key, so one letter is too little.
func KeyRest(query string) string {
	w := strings.ToLower(LastWord(query))
	if utf8.RuneCountInString(w) < 2 || strings.Contains(w, ":") {
		return ""
	}
	rest, found := "", 0
	for _, k := range Keys {
		if strings.HasPrefix(k, w) {
			rest = k[len(w):]
			found++
		}
	}
	if found != 1 {
		return ""
	}
	return rest
}

// ValueTerm says word is a key whose values can be listed, with what it has
// of a value so far. A size or an age has none: it is a bound.
func ValueTerm(word string) (key, value string, ok bool) {
	k, v, found := strings.Cut(word, ":")
	key = strings.ToLower(k) + ":"
	if !found || (key != NameKey && key != FromKey) {
		return "", "", false
	}
	return key, v, true
}

// IsKey says word starts with a key, so that the filter line can draw the
// key apart; key is the key as typed, with its colon.
func IsKey(word string) (key string, ok bool) {
	k, _, found := strings.Cut(word, ":")
	if !found || !slices.Contains(Keys, strings.ToLower(k)+":") {
		return "", false
	}
	return k + ":", true
}

// cmpCount orders values by how many files have them, most first, then by
// name.
func cmpCount(count map[string]int) func(a, b string) int {
	return func(a, b string) int {
		return cmp.Or(count[b]-count[a], cmp.Compare(strings.ToLower(a), strings.ToLower(b)))
	}
}

// Candidates are the values the last word of query, a name: or from: term,
// may be completed to, from values: one for each file the rest of the query
// leaves. head is query up to the value; what most files have comes first,
// and a value is offered only when it starts with what was typed.
func Candidates(query string, values []string) (head string, cands []string) {
	word := LastWord(query)
	_, value, ok := ValueTerm(word)
	if !ok {
		return "", nil
	}
	low := strings.ToLower(value)
	count := map[string]int{}
	for _, v := range values {
		if l := strings.ToLower(v); l != low && strings.HasPrefix(l, low) {
			count[v]++
		}
	}
	for v := range count {
		cands = append(cands, v)
	}
	slices.SortFunc(cands, cmpCount(count))
	return query[:len(query)-len(value)], cands
}
