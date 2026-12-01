package source

import (
	"reflect"
	"testing"
)

func texts(toks []Token) []string {
	var out []string
	for _, t := range toks {
		out = append(out, t.Text)
	}
	return out
}

func TestLexKotlin(t *testing.T) {
	src := `// comment val hidden = 1.dp
object Spacing {
    /* block /* nested */ still comment */
    val md = 12.dp
    val label = "a // not a comment"
    val c = Color(0xFF1A2B3C)
    val f = 1.5f
}`
	got := texts(Lex(src))
	want := []string{"object", "Spacing", "{", "val", "md", "=", "12", ".", "dp",
		"val", "label", "=", "a // not a comment",
		"val", "c", "=", "Color", "(", "0xFF1A2B3C", ")",
		"val", "f", "=", "1.5f", "}"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestLexLines(t *testing.T) {
	toks := Lex("a\n\"\"\"x\ny\"\"\"\nb")
	if toks[0].Line != 1 || toks[1].Kind != String || toks[1].Text != "x\ny" || toks[2].Line != 4 {
		t.Fatalf("toks = %+v", toks)
	}
}

func TestLexSwift(t *testing.T) {
	src := `extension Font {
    static let titleSmall = Font.system(size: 16, weight: .semibold) // trailing
    static let raw = #"a "quoted" b"#
}`
	got := texts(Lex(src))
	want := []string{"extension", "Font", "{", "static", "let", "titleSmall", "=", "Font", ".", "system",
		"(", "size", ":", "16", ",", "weight", ":", ".", "semibold", ")",
		"static", "let", "raw", "=", `a "quoted" b`, "}"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestMatching(t *testing.T) {
	toks := Lex("f(a(b), [c]) { d }")
	if j := Matching(toks, 1); toks[j].Text != ")" || j != 10 {
		t.Fatalf("Matching = %d", j)
	}
	if Matching(toks, 0) != -1 {
		t.Fatal("non-bracket must return -1")
	}
}
