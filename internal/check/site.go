package check

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

// Site is the code an element is drawn by: a token range of one file.
type Site struct {
	File   string
	Line   int
	Toks   []source.Token
	Anchor string // as written by the caller, or "file:line (text)" when derived
}

// code holds the lexed source files of a repo and its string resources.
type code struct {
	root  string            // first root
	paths map[string]string // reported name -> path to read
	files map[discover.Platform][]string
	lexed map[string][]source.Token
	// resources maps a displayed string to the resource keys holding it,
	// per platform (Android strings.xml, iOS .strings).
	resources map[discover.Platform]map[string][]string
}

func load(roots []string) (*code, error) {
	all, err := discover.Files(roots...)
	if err != nil {
		return nil, err
	}
	c := &code{root: roots[0], paths: map[string]string{}, files: map[discover.Platform][]string{}, lexed: map[string][]source.Token{},
		resources: map[discover.Platform]map[string][]string{discover.Android: {}, discover.IOS: {}}}
	for _, file := range all {
		f := file.Name
		c.paths[f] = file.Path
		switch {
		case strings.HasSuffix(f, ".kt"):
			c.files[discover.Android] = append(c.files[discover.Android], f)
		case strings.HasSuffix(f, ".swift"):
			c.files[discover.IOS] = append(c.files[discover.IOS], f)
		case filepath.Base(f) == "strings.xml" && strings.HasPrefix(filepath.Base(filepath.Dir(f)), "values"):
			c.androidStrings(f)
		case strings.HasSuffix(f, ".strings"):
			c.appleStrings(f)
		}
	}
	return c, nil
}

// path is where a reported name is read from; a name not listed (an anchor
// to an unlisted file) is read relative to the first root.
func (c *code) path(rel string) string {
	if p, ok := c.paths[rel]; ok {
		return p
	}
	return filepath.Join(c.root, rel)
}

func (c *code) toks(rel string) ([]source.Token, error) {
	if t, ok := c.lexed[rel]; ok {
		return t, nil
	}
	src, err := os.ReadFile(c.path(rel))
	if err != nil {
		return nil, err
	}
	t := source.Lex(string(src))
	c.lexed[rel] = t
	return t, nil
}

func (c *code) addResource(p discover.Platform, text, key string) {
	for _, k := range c.resources[p][text] {
		if k == key {
			return // the same key in another locale or variant
		}
	}
	c.resources[p][text] = append(c.resources[p][text], key)
}

func (c *code) androidStrings(rel string) {
	src, err := os.ReadFile(c.path(rel))
	if err != nil {
		return
	}
	var doc struct {
		Strings []struct {
			Name string `xml:"name,attr"`
			Text string `xml:",chardata"`
		} `xml:"string"`
	}
	if xml.Unmarshal(src, &doc) != nil {
		return
	}
	unescape := strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\n`, "\n", `\@`, `@`, `\?`, `?`)
	for _, s := range doc.Strings {
		c.addResource(discover.Android, unescape.Replace(strings.TrimSpace(s.Text)), s.Name)
	}
}

// appleStrings reads `"key" = "value";` pairs.
func (c *code) appleStrings(rel string) {
	src, err := os.ReadFile(c.path(rel))
	if err != nil {
		return
	}
	t := source.Lex(string(src))
	for i := 0; i+2 < len(t); i++ {
		if t[i].Kind == source.String && t[i+1].Is("=") && t[i+2].Kind == source.String {
			c.addResource(discover.IOS, t[i+2].Text, t[i].Text)
		}
	}
}

// symbolSite returns the body of the function or type named by an explicit
// anchor "path#Symbol".
func (c *code) symbolSite(anchor string) (*Site, error) {
	file, symbol, ok := strings.Cut(anchor, "#")
	if !ok || file == "" || symbol == "" {
		return nil, fmt.Errorf("anchor %q is not path#Symbol", anchor)
	}
	toks, err := c.toks(file)
	if err != nil {
		return nil, fmt.Errorf("anchor file %s not readable", file)
	}
	for k, t := range toks {
		if t.Kind != source.Ident || t.Text != symbol || !declaredOnLine(toks, k) {
			continue
		}
		j := k + 1
		if j < len(toks) && toks[j].Is("(") {
			j = source.Matching(toks, j) + 1
			if j == 0 {
				continue
			}
		}
		for j < len(toks) && !toks[j].Is("{") && !toks[j].Is("=") {
			j++
		}
		if j >= len(toks) || !toks[j].Is("{") {
			continue
		}
		end := source.Matching(toks, j)
		if end < 0 {
			continue
		}
		return &Site{File: file, Line: t.Line, Toks: toks[j : end+1], Anchor: anchor}, nil
	}
	return nil, fmt.Errorf("symbol %s with a body not found in %s", symbol, file)
}

var declKeywords = map[string]bool{
	"fun": true, "class": true, "object": true, "interface": true, "val": true, "var": true,
	"func": true, "struct": true, "enum": true, "extension": true, "let": true,
}

func declaredOnLine(toks []source.Token, k int) bool {
	for j := k - 1; j >= 0 && toks[j].Line == toks[k].Line; j-- {
		if toks[j].Kind == source.Ident && declKeywords[toks[j].Text] {
			return true
		}
	}
	return false
}

// textSite finds the code that draws a text element on a platform: the one
// place that uses its characters, as a string literal or through a string
// resource. Zero or several places give no site.
func (c *code) textSite(p discover.Platform, text string) (*Site, string) {
	type hit struct {
		file string
		at   int
	}
	var hits []hit
	keys := c.resources[p][text]
	for _, f := range c.files[p] {
		toks, err := c.toks(f)
		if err != nil {
			continue
		}
		for k, t := range toks {
			if t.Kind == source.String && t.Text == text {
				hits = append(hits, hit{f, k})
				continue
			}
			for _, key := range keys {
				switch {
				case p == discover.IOS && t.Kind == source.String && t.Text == key:
					hits = append(hits, hit{f, k})
				case p == discover.Android && t.Kind == source.Ident && t.Text == key && k >= 2 && toks[k-1].Is(".") && toks[k-2].Is("string"):
					hits = append(hits, hit{f, k})
				}
			}
		}
	}
	switch len(hits) {
	case 0:
		return nil, "text not found in code"
	case 1:
	default:
		return nil, fmt.Sprintf("text used in %d places", len(hits))
	}
	h := hits[0]
	toks := c.lexed[h.file]
	start, end, ok := enclosingCall(toks, h.at)
	if !ok {
		return nil, "text is not inside a call"
	}
	return &Site{File: h.file, Line: toks[h.at].Line, Toks: toks[start : end+1],
		Anchor: fmt.Sprintf("%s:%d (text)", h.file, toks[h.at].Line)}, ""
}

// enclosingCall returns the call that draws the token at i: the innermost
// call around it whose callee starts with an upper-case letter (Compose
// composables and SwiftUI views; lower-case callees such as stringResource
// are helpers and are climbed out of), together with the modifier chain
// that follows it (`.font(...)`, `.padding(...)`).
func enclosingCall(toks []source.Token, i int) (int, int, bool) {
	at := i
	for {
		open := -1
		depth := 0
		for j := at - 1; j >= 0; j-- {
			switch {
			case toks[j].Is(")") || toks[j].Is("]") || toks[j].Is("}"):
				depth++
			case toks[j].Is("(") || toks[j].Is("[") || toks[j].Is("{"):
				if depth == 0 {
					open = j
				} else {
					depth--
				}
			}
			if open >= 0 {
				break
			}
		}
		if open < 1 {
			return 0, 0, false
		}
		if !toks[open].Is("(") {
			return 0, 0, false // a block or list: the text is not an argument
		}
		if toks[open-1].Kind != source.Ident {
			at = open
			continue
		}
		r := []rune(toks[open-1].Text)
		if !unicode.IsUpper(r[0]) {
			at = open
			continue
		}
		end := source.Matching(toks, open)
		if end < 0 {
			return 0, 0, false
		}
		for end+2 < len(toks) && toks[end+1].Is(".") && toks[end+2].Kind == source.Ident {
			end += 2
			if end+1 < len(toks) && toks[end+1].Is("(") {
				if m := source.Matching(toks, end+1); m > 0 {
					end = m
				}
			}
		}
		return open - 1, end, true
	}
}
