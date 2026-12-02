package discover

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/canon"
)

type valuesXML struct {
	Colors []resItem `xml:"color"`
	Dimens []resItem `xml:"dimen"`
}

type resItem struct {
	Name  string `xml:"name,attr"`
	Value string `xml:",chardata"`
	Line  int    `xml:"-"`
}

// androidValues reads <color> and <dimen> items of res/values*/ files.
// A "-night" qualifier marks the dark mode; @color/x and @dimen/x are aliases.
func (c *collector) androidValues(file string, data []byte) {
	var v valuesXML
	if xml.Unmarshal(data, &v) != nil {
		return
	}
	mode := ""
	if strings.Contains(filepath.Base(filepath.Dir(file)), "-night") {
		mode = "dark"
	}
	lines := lineIndex(string(data))
	for _, it := range v.Colors {
		val := strings.TrimSpace(it.Value)
		t := Token{Platform: Android, Category: Colour, Name: it.Name, Qualified: "R.color." + it.Name, Mode: mode, File: file, Line: lines(`name="` + it.Name + `"`)}
		switch {
		case strings.HasPrefix(val, "@color/"):
			t.alias = "R.color." + strings.TrimPrefix(val, "@color/")
			c.add(t)
		default:
			if hex, ok := canon.CSSHex(val); ok {
				t.Value = hex
				c.add(t)
			} else {
				c.skip(Unresolved{Platform: Android, Category: Colour, Name: it.Name, File: file, Line: t.Line, Reason: "colour value " + strconv.Quote(val)})
			}
		}
	}
	for _, it := range v.Dimens {
		val := strings.TrimSpace(it.Value)
		cat := lengthCategory(it.Name, nil, file)
		t := Token{Platform: Android, Category: cat, Name: it.Name, Qualified: "R.dimen." + it.Name, File: file, Line: lines(`name="` + it.Name + `"`)}
		switch {
		case strings.HasPrefix(val, "@dimen/"):
			t.alias = "R.dimen." + strings.TrimPrefix(val, "@dimen/")
			c.add(t)
		case strings.HasSuffix(val, "dp") || strings.HasSuffix(val, "dip"):
			if n, ok := canon.ParseNumber(strings.TrimSuffix(strings.TrimSuffix(val, "dip"), "dp")); ok {
				t.Value = canon.Num(n)
				c.add(t)
			}
		default:
			// sp, px, mm... are not layout lengths in dp; not spacing tokens.
		}
	}
}

// colorset reads an Xcode asset-catalog colour (Name.colorset/Contents.json).
// Components may be floats ("0.957"), 8-bit hex ("0xF4") or 8-bit integers.
func (c *collector) colorset(file string, data []byte) {
	var doc struct {
		Colors []struct {
			Color struct {
				Components map[string]string `json:"components"`
			} `json:"color"`
			Appearances []struct {
				Appearance string `json:"appearance"`
				Value      string `json:"value"`
			} `json:"appearances"`
		} `json:"colors"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return
	}
	name := strings.TrimSuffix(filepath.Base(filepath.Dir(file)), ".colorset")
	for _, col := range doc.Colors {
		mode := ""
		for _, a := range col.Appearances {
			if a.Appearance == "luminosity" && a.Value == "dark" {
				mode = "dark"
			}
		}
		if mode == "" && len(col.Appearances) > 0 {
			continue // high-contrast or other variants are not the base colour
		}
		comp := col.Color.Components
		r, okR := component(comp["red"])
		g, okG := component(comp["green"])
		b, okB := component(comp["blue"])
		a, okA := component(comp["alpha"])
		if !okA {
			a, okA = 1, true
		}
		if !okR || !okG || !okB || !okA {
			c.skip(Unresolved{Platform: IOS, Category: Colour, Name: name, File: file, Line: 1, Reason: "colour components are not sRGB numbers"})
			continue
		}
		c.add(Token{Platform: IOS, Category: Colour, Name: name, Qualified: name, Value: canon.RGBA(r, g, b, a), Mode: mode, File: file, Line: 1})
	}
}

func component(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return 0, false
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		v, err := strconv.ParseInt(s[2:], 16, 64)
		return float64(v) / 255, err == nil
	case strings.Contains(s, "."):
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil
	default:
		v, err := strconv.Atoi(s)
		return float64(v) / 255, err == nil
	}
}

// lineIndex returns a function giving the 1-based line of the first
// occurrence of a substring (0 when absent).
func lineIndex(src string) func(string) int {
	return func(sub string) int {
		i := strings.Index(src, sub)
		if i < 0 {
			return 0
		}
		return strings.Count(src[:i], "\n") + 1
	}
}

// isDrawable reports a file directly in an Android drawable directory
// (res/drawable*, composeResources/drawable*). Launcher icons live in
// mipmap* and are not part of the design system.
func isDrawable(rel string) bool {
	dir := filepath.Base(filepath.Dir(rel))
	parent := filepath.Base(filepath.Dir(filepath.Dir(rel)))
	if dir != "drawable" && !strings.HasPrefix(dir, "drawable-") {
		return false
	}
	if parent != "res" && parent != "composeResources" {
		return false
	}
	switch filepath.Ext(rel) {
	case ".xml", ".png", ".webp", ".jpg", ".svg":
		return true
	}
	return false
}

// androidDrawable records a drawable as an icon. An XML drawable counts
// only when it is a vector; shapes and selectors are not pictures.
func (c *collector) androidDrawable(rel, path string) {
	if filepath.Ext(rel) == ".xml" {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		dec := xml.NewDecoder(f)
		for {
			tok, err := dec.Token()
			if err != nil {
				return
			}
			if se, ok := tok.(xml.StartElement); ok {
				if se.Name.Local != "vector" {
					return
				}
				break
			}
		}
	}
	name := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	ns := "R.drawable."
	if filepath.Base(filepath.Dir(filepath.Dir(rel))) == "composeResources" {
		ns = "Res.drawable."
	}
	c.add(Token{Platform: Android, Category: Icon, Name: name, Qualified: ns + name, File: rel, Line: 1})
}

// isAssetSet reports the Contents.json of an asset-catalog image or symbol set.
func isAssetSet(rel string) bool {
	dir := filepath.Dir(rel)
	return filepath.Base(rel) == "Contents.json" && strings.Contains(rel, ".xcassets/") &&
		(strings.HasSuffix(dir, ".imageset") || strings.HasSuffix(dir, ".symbolset"))
}

func (c *collector) assetSet(rel string) {
	set := filepath.Base(filepath.Dir(rel))
	name := strings.TrimSuffix(set, filepath.Ext(set))
	c.add(Token{Platform: IOS, Category: Icon, Name: name, Qualified: name, File: rel, Line: 1})
}
