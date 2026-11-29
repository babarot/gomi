package query

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	const G = 1 << 30
	tests := []struct {
		in   string
		want Query
	}{
		{"", Query{}},
		{"main go", Query{Words: []string{"main", "go"}}},
		{"name:ISO from:~/src", Query{Name: []string{"iso"}, From: []string{"~/src"}}},
		{"size:>10GB size:<=1.5g", Query{Size: []Bound{{">", 10 * G}, {"<=", 1.5 * G}}}},
		{"SIZE:>1k", Query{Size: []Bound{{">", 1024}}}},
		{"size:>100", Query{Size: []Bound{{">", 100}}}},
		{"deleted:<7d", Query{Deleted: []Bound{{"<", float64(7 * day)}}}},
		{"deleted:>2mo", Query{Deleted: []Bound{{">", float64(60 * day)}}}},
		// still being typed: narrows nothing
		{"size: size:> deleted:<7 name:", Query{}},
		// not readable: a plain word, which leaves no files
		{"size:>10x", Query{Words: []string{"size:>10x"}}},
		{"size:10gb", Query{Words: []string{"size:10gb"}}},
		{"deleted:>7x", Query{Words: []string{"deleted:>7x"}}},
		// an unknown key is a plain word
		{"foo:bar c:\\tmp", Query{Words: []string{"foo:bar", "c:\\tmp"}}},
	}
	for _, tt := range tests {
		if got := Parse(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestQuery_EmptyAndText(t *testing.T) {
	if !Parse("size:> name:").Empty() {
		t.Error("terms being typed narrow something")
	}
	q := Parse("Foo  size:>1k BAR")
	if q.Empty() {
		t.Error("a query with words is empty")
	}
	if got := q.Text(); got != "foo bar" {
		t.Errorf("Text() = %q, want %q", got, "foo bar")
	}
}

func TestQuery_MatchTerms(t *testing.T) {
	it := Item{
		Name: "Ubuntu.iso", Dir: "/home/user/Downloads", Shown: "~/Downloads",
		Size: 6 << 30, SizeKnown: true, Age: 3 * day,
	}
	tests := []struct {
		q    string
		want bool
	}{
		{"", true},
		{"name:ubu", true},
		{"name:deb", false},
		{"name:deb name:iso", true},
		{"from:~/down", true},
		{"from:/home/user", true},
		{"from:~/src", false},
		{"size:>1g", true},
		{"size:>10g", false},
		{"size:>1g size:<10g", true},
		{"size:>1g size:<2g", false},
		{"deleted:<7d", true},
		{"deleted:>7d", false},
		{"name:iso size:>1g deleted:<1w from:down", true},
	}
	for _, tt := range tests {
		if got := Parse(tt.q).MatchTerms(it); got != tt.want {
			t.Errorf("%q: MatchTerms = %v, want %v", tt.q, got, tt.want)
		}
	}

	// a size not known yet holds until it is known
	it.SizeKnown = false
	if !Parse("size:>10g").MatchTerms(it) {
		t.Error("a file not sized yet is dropped by size:")
	}
}

func TestBoundHint(t *testing.T) {
	tests := map[string]string{
		"size:":       ">10GB, <1MB, also >= and <=",
		"size:>":      "10GB",
		"size:>10":    " bytes, or KB, MB, GB, TB",
		"size:>1.":    " bytes, or KB, MB, GB, TB",
		"size:>10g":   "",
		"size:>10x":   "  not a size: try size:>10GB",
		"deleted:":    "<7d within 7 days, >1y over a year ago",
		"deleted:<":   "7d",
		"deleted:<7":  " m, h, d, w, mo or y",
		"deleted:7d":  "  not an age: try deleted:<7d",
		"deleted:<7d": "",
		"name:":       "",
		"main":        "",
	}
	for in, want := range tests {
		if got := BoundHint(in); got != want {
			t.Errorf("BoundHint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKeyRest(t *testing.T) {
	tests := map[string]string{
		"":          "",
		"s":         "", // one letter is too little
		"si":        "ze:",
		"foo si":    "ze:",
		"na":        "me:",
		"fr":        "om:",
		"de":        "leted:",
		"SI":        "ze:",
		"size:":     "",
		"main.go":   "",
		"foo ":      "",
		"deleted:<": "",
	}
	for in, want := range tests {
		if got := KeyRest(in); got != want {
			t.Errorf("KeyRest(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsKey(t *testing.T) {
	for in, want := range map[string]string{"size:>1g": "size:", "FROM:x": "FROM:", "foo:bar": "", "main": ""} {
		got, ok := IsKey(in)
		if got != want || ok != (want != "") {
			t.Errorf("IsKey(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
}

func TestCandidates(t *testing.T) {
	values := []string{"~/src/webapp", "~/backups", "~/src/webapp", "~/docs", "~/src/cli"}
	head, cands := Candidates("size:>1g from:", values)
	if head != "size:>1g from:" {
		t.Errorf("head = %q", head)
	}
	if want := []string{"~/src/webapp", "~/backups", "~/docs", "~/src/cli"}; !reflect.DeepEqual(cands, want) {
		t.Errorf("cands = %v, want %v", cands, want)
	}
	_, cands = Candidates("from:~/SRC", values)
	if want := []string{"~/src/webapp", "~/src/cli"}; !reflect.DeepEqual(cands, want) {
		t.Errorf("cands = %v, want %v", cands, want)
	}
	if _, cands := Candidates("size:", values); cands != nil {
		t.Errorf("size: has values: %v", cands)
	}
	// a value already typed whole is not offered again
	if _, cands := Candidates("from:~/docs", values); cands != nil {
		t.Errorf("cands = %v, want none", cands)
	}
}

func TestLastWord(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "a b": "b", "a ": "", "a\u3000b": "b"} {
		if got := LastWord(in); got != want {
			t.Errorf("LastWord(%q) = %q, want %q", in, got, want)
		}
	}
}
