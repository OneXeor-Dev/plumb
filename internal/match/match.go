// Package match maps Figma element values to the design-system tokens found
// in code. A Figma style name wins over values; a value is matched only
// exactly; when several tokens fit, all are reported and none is chosen.
package match

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
)

// Match kinds.
const (
	ByName    = "name"
	ByValue   = "value"
	Ambiguous = "ambiguous"
	OffScale  = "off-scale"
	None      = "none"
	// Nearest is a value with no exact token mapped to the nearest token of
	// its role, under the contract policy "nearest+warn"; always a warning.
	Nearest = "nearest"
	// Mapped is a component the contract maps to a code component.
	Mapped = "mapped"
)

// Warning kinds.
const (
	WarnNearest   = "nearest"
	WarnNotMapped = "not-mapped"
	WarnOffScale  = "off-scale" // under the contract policy "error"
)

// Warning is a contract finding of matrix: a value mapped to the nearest
// token, a value off the scale under the error policy, or a Figma component
// the contract does not map.
type Warning struct {
	Kind      string            `json:"kind"`
	ElementID string            `json:"element_id,omitempty"`
	Path      string            `json:"path,omitempty"`
	Prop      string            `json:"prop,omitempty"`
	Platform  discover.Platform `json:"platform,omitempty"`
	Value     string            `json:"value"`
	Token     string            `json:"token,omitempty"`
	CodeValue string            `json:"code_value,omitempty"`
}

// Situations: where the design system lives, per platform and category.
const (
	FigmaAndCode = "figma+code"
	FigmaOnly    = "figma-only"
	CodeOnly     = "code-only"
	Nowhere      = "none"
)

// Ref is the code side of one property on one platform.
type Ref struct {
	Match      string      `json:"match"`
	Token      string      `json:"token,omitempty"`
	Value      string      `json:"value,omitempty"`
	File       string      `json:"file,omitempty"`
	Line       int         `json:"line,omitempty"`
	Candidates []Candidate `json:"candidates,omitempty"`
}

// Candidate is a token offered when the match is ambiguous or off-scale.
type Candidate struct {
	Token string `json:"token"`
	Value string `json:"value"`
	File  string `json:"file"`
	Line  int    `json:"line"`
}

// Prop is a Figma property with its code refs. Plan is filled by the caller
// in a plan file: the token chosen per platform where it differs from the
// matched one or none was matched.
type Prop struct {
	figma.Prop
	Refs map[discover.Platform]*Ref   `json:"refs,omitempty"`
	Plan map[discover.Platform]string `json:"plan,omitempty"`
}

// Element is a Figma element with matched props. Anchors tie it to code
// ("path/File.kt#Symbol"); matrix emits them empty for the caller to fill.
type Element struct {
	ID      string                       `json:"id"`
	Path    string                       `json:"path"`
	Kind    figma.Kind                   `json:"kind"`
	Text    string                       `json:"text,omitempty"`
	Anchors map[discover.Platform]string `json:"anchors"`
	Props   []Prop                       `json:"props"`
	// NotBuilt, set in a plan, is why the code does not build this element
	// (the frame is only the closest design); check skips it, text ties included.
	NotBuilt string `json:"not_built,omitempty"`
}

// Situation is the DS situation of one platform and category.
type Situation struct {
	Platform  discover.Platform `json:"platform"`
	Category  discover.Category `json:"category"`
	Situation string            `json:"situation"`
}

// Drift is a Figma style whose code token of the same name has another value.
type Drift struct {
	Category   discover.Category `json:"category"`
	FigmaName  string            `json:"figma_name"`
	FigmaValue string            `json:"figma_value"`
	Platform   discover.Platform `json:"platform"`
	Token      string            `json:"token"`
	CodeValue  string            `json:"code_value"`
	File       string            `json:"file"`
	Line       int               `json:"line"`
}

// Candidate DS value: a raw value used by two or more elements where no
// design system exists for its category.
type DSCandidate struct {
	Category discover.Category `json:"category"`
	Value    string            `json:"value"`
	Nodes    []string          `json:"nodes"`
}

// Matrix is the result of matching.
type Matrix struct {
	Situations   []Situation   `json:"situations"`
	Elements     []Element     `json:"elements"`
	Drift        []Drift       `json:"drift"`
	DSCandidates []DSCandidate `json:"ds_candidates"`
	Warnings     []Warning     `json:"warnings,omitempty"`
}

// Category of a Figma property; "" for properties not matched in v0.1.
func Category(prop string) discover.Category {
	switch {
	case prop == "type":
		return discover.Type
	case prop == "fill" || prop == "stroke":
		return discover.Colour
	case prop == "gap" || strings.HasPrefix(prop, "padding_"):
		return discover.Spacing
	case prop == "radius":
		return discover.Radius
	case prop == "icon":
		return discover.Icon
	case prop == "component":
		return discover.Component
	}
	return ""
}

// identity reports whether a category is matched by name only (icons and
// components have no value to compare).
func identity(cat discover.Category) bool { return cat == discover.Icon || cat == discover.Component }

var categories = []discover.Category{discover.Type, discover.Colour, discover.Spacing, discover.Radius}

// Build matches elements against the discovered tokens.
func Build(elements []figma.Element, rep *discover.Report) *Matrix {
	m := &Matrix{Drift: []Drift{}, DSCandidates: []DSCandidate{}}
	named := map[discover.Category]bool{}
	for _, el := range elements {
		for _, p := range el.Props {
			if p.FigmaName != "" {
				named[Category(p.Prop)] = true
			}
		}
	}
	situation := map[discover.Platform]map[discover.Category]string{}
	for _, pl := range rep.Platforms {
		situation[pl] = map[discover.Category]string{}
		for _, cat := range categories {
			hasCode := len(Tokens(rep, pl, cat)) > 0
			s := Nowhere
			switch {
			case named[cat] && hasCode:
				s = FigmaAndCode
			case named[cat]:
				s = FigmaOnly
			case hasCode:
				s = CodeOnly
			}
			situation[pl][cat] = s
			m.Situations = append(m.Situations, Situation{Platform: pl, Category: cat, Situation: s})
		}
	}

	repeated := map[discover.Category]map[string][]string{}
	driftSeen := map[string]bool{}
	for _, el := range elements {
		out := Element{ID: el.ID, Path: el.Path, Kind: el.Kind, Text: el.Text, Anchors: map[discover.Platform]string{}, Props: []Prop{}}
		for _, pl := range rep.Platforms {
			out.Anchors[pl] = ""
		}
		for _, p := range el.Props {
			mp := Prop{Prop: p}
			cat := Category(p.Prop)
			if cat != "" {
				mp.Refs = map[discover.Platform]*Ref{}
				if identity(cat) {
					mapping, mapped := component(rep.Contract, p)
					for _, pl := range rep.Platforms {
						if code := mapping[pl]; code != "" {
							mp.Refs[pl] = byContract(code, Tokens(rep, pl, cat))
							continue
						}
						mp.Refs[pl] = byIdentity(p.Value, Tokens(rep, pl, cat))
					}
					if cat == discover.Component && !mapped && rep.Contract != nil && len(rep.Contract.Components) > 0 {
						m.Warnings = append(m.Warnings, Warning{Kind: WarnNotMapped, ElementID: el.ID, Path: el.Path, Prop: p.Prop, Value: p.Value})
					}
					out.Props = append(out.Props, mp)
					continue
				}
				for _, pl := range rep.Platforms {
					ref, drift := resolve(p, cat, Tokens(rep, pl, cat))
					if ref.Match == OffScale && rep.Contract.Strict(pl, cat) {
						switch rep.Contract.Policy {
						case "nearest+warn":
							ref = nearestRef(cat, p.Value, Tokens(rep, pl, cat), ref)
							if ref.Match == Nearest {
								m.Warnings = append(m.Warnings, Warning{Kind: WarnNearest, ElementID: el.ID, Path: el.Path, Prop: p.Prop,
									Platform: pl, Value: p.Value, Token: ref.Token, CodeValue: ref.Value})
							}
						case "error":
							m.Warnings = append(m.Warnings, Warning{Kind: WarnOffScale, ElementID: el.ID, Path: el.Path, Prop: p.Prop,
								Platform: pl, Value: p.Value})
						}
					}
					mp.Refs[pl] = ref
					if drift != nil {
						drift.Platform = pl
						key := drift.FigmaName + "\x00" + string(pl) + "\x00" + drift.Token
						if !driftSeen[key] { // one entry per style, not per element using it
							driftSeen[key] = true
							m.Drift = append(m.Drift, *drift)
						}
					}
				}
				if repeated[cat] == nil {
					repeated[cat] = map[string][]string{}
				}
				repeated[cat][p.Value] = appendOnce(repeated[cat][p.Value], el.ID)
			}
			out.Props = append(out.Props, mp)
		}
		m.Elements = append(m.Elements, out)
	}

	for _, cat := range categories {
		if !nowhereOnAll(situation, cat) {
			continue
		}
		var values []string
		for v, nodes := range repeated[cat] {
			if len(nodes) >= 2 {
				values = append(values, v)
			}
		}
		sort.Strings(values)
		for _, v := range values {
			m.DSCandidates = append(m.DSCandidates, DSCandidate{Category: cat, Value: v, Nodes: repeated[cat][v]})
		}
	}
	return m
}

func nowhereOnAll(situation map[discover.Platform]map[discover.Category]string, cat discover.Category) bool {
	for _, byCat := range situation {
		if byCat[cat] != Nowhere {
			return false
		}
	}
	return true
}

func appendOnce(list []string, id string) []string {
	for _, x := range list {
		if x == id {
			return list
		}
	}
	return append(list, id)
}

// Tokens returns the light-mode tokens of a category on a platform. Lengths
// whose declaration does not say spacing or radius (dimension) are eligible
// for both.
//
// The same token declared identically in parallel source sets (one per
// build variant) is one token, not two candidates.
//
// A category the design-system contract configures is strict: only the
// tokens of its role, no dimension.
func Tokens(rep *discover.Report, pl discover.Platform, cat discover.Category) []discover.Token {
	strict := rep.Contract.Strict(pl, cat)
	var out []discover.Token
	seen := map[string]bool{}
	for _, t := range rep.Tokens {
		key := t.Qualified + "\x00" + t.Value
		if t.Platform == pl && seen[key] {
			continue
		}
		if t.Platform != pl || t.Mode != "" {
			continue
		}
		if t.Category == cat || (!strict && t.Category == discover.Dimension && (cat == discover.Spacing || cat == discover.Radius)) {
			out = append(out, t)
			seen[key] = true
		}
	}
	return out
}

// resolve matches one property on one platform.
func resolve(p figma.Prop, cat discover.Category, toks []discover.Token) (*Ref, *Drift) {
	if p.FigmaName != "" {
		if hits := byName(p.FigmaName, toks); len(hits) == 1 {
			t := hits[0]
			ref := &Ref{Match: ByName, Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line}
			if !SameValue(cat, p.Value, t.Value) {
				return ref, &Drift{Category: cat, FigmaName: p.FigmaName, FigmaValue: p.Value, Token: t.Qualified, CodeValue: t.Value, File: t.File, Line: t.Line}
			}
			return ref, nil
		} else if len(hits) > 1 {
			return &Ref{Match: Ambiguous, Candidates: candidates(hits)}, nil
		}
	}
	if len(toks) == 0 {
		return &Ref{Match: None}, nil
	}
	var hits []discover.Token
	for _, t := range toks {
		if SameValue(cat, p.Value, t.Value) {
			hits = append(hits, t)
		}
	}
	hits = dropAliases(hits)
	switch len(hits) {
	case 1:
		t := hits[0]
		return &Ref{Match: ByValue, Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line}, nil
	case 0:
		return &Ref{Match: OffScale, Candidates: nearest(cat, p.Value, toks)}, nil
	default:
		return &Ref{Match: Ambiguous, Candidates: candidates(hits)}, nil
	}
}

// component returns the contract mapping of a Figma component prop, by
// component name or component key.
func component(ct *discover.Contract, p figma.Prop) (map[discover.Platform]string, bool) {
	if ct == nil || p.Prop != "component" {
		return nil, false
	}
	if m, ok := ct.Components[p.Value]; ok {
		return m, true
	}
	if m, ok := ct.Components[p.ComponentKey]; ok && p.ComponentKey != "" {
		return m, true
	}
	return nil, false
}

// byContract is the code component the contract names (validated to exist
// when the contract was applied).
func byContract(code string, toks []discover.Token) *Ref {
	for _, t := range toks {
		if t.Name == code || t.Qualified == code {
			return &Ref{Match: Mapped, Token: t.Qualified, File: t.File, Line: t.Line}
		}
	}
	return &Ref{Match: None}
}

// nearestRef picks the one token of the role closest to the value. Equally
// close distinct tokens leave the value off-scale with both as candidates:
// the policy approximates a value, it does not pick between names.
func nearestRef(cat discover.Category, value string, toks []discover.Token, offScale *Ref) *Ref {
	best := -1.0
	var hits []discover.Token
	for _, t := range dropAliases(toks) {
		d, ok := distance(cat, value, t.Value)
		if !ok {
			continue
		}
		switch {
		case best < 0 || d < best:
			best, hits = d, []discover.Token{t}
		case d == best:
			hits = append(hits, t)
		}
	}
	hits = dropAliases(hits)
	switch len(hits) {
	case 0:
		return offScale
	case 1:
		t := hits[0]
		return &Ref{Match: Nearest, Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line}
	}
	return &Ref{Match: OffScale, Candidates: candidates(hits)}
}

// distance between a Figma value and a code value of one category: the
// absolute difference for lengths, the Euclidean distance of the RGBA
// channels for colours, and for type the size difference plus the line
// height difference plus a hundredth of the weight difference, over the
// parts both sides state.
func distance(cat discover.Category, figmaValue, codeValue string) (float64, bool) {
	switch cat {
	case discover.Colour:
		a, ok1 := channels(figmaValue)
		b, ok2 := channels(codeValue)
		if !ok1 || !ok2 {
			return 0, false
		}
		sum := 0.0
		for i := range a {
			sum += (a[i] - b[i]) * (a[i] - b[i])
		}
		return math.Sqrt(sum), true
	case discover.Type:
		f, c := strings.Split(figmaValue, "/"), strings.Split(codeValue, "/")
		if len(f) != 3 || len(c) != 3 {
			return 0, false
		}
		d, compared := 0.0, 0
		for i, scale := range []float64{1, 1, 0.01} {
			x, err1 := strconv.ParseFloat(f[i], 64)
			y, err2 := strconv.ParseFloat(c[i], 64)
			if err1 != nil || err2 != nil {
				continue
			}
			d += math.Abs(x-y) * scale
			compared++
		}
		return d, compared > 0 && c[0] != "-"
	}
	x, err1 := strconv.ParseFloat(figmaValue, 64)
	y, err2 := strconv.ParseFloat(codeValue, 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return math.Abs(x - y), true
}

// channels parses #RRGGBBAA.
func channels(v string) ([4]float64, bool) {
	var out [4]float64
	if len(v) != 9 || v[0] != '#' {
		return out, false
	}
	for i := range out {
		n, err := strconv.ParseUint(v[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return out, false
		}
		out[i] = float64(n)
	}
	return out, true
}

// byIdentity matches an icon or component name. A code name whose words
// equal the end of the Figma name ("Icons/Arrow Back" -> arrow_back) is a
// match, longest first. Otherwise a code name that ends with the words of the
// Figma name's last segment ("Icons/Close" -> ic_close) is only a candidate:
// accepting it would need a list of prefixes, or a guess.
func byIdentity(figmaName string, toks []discover.Token) *Ref {
	if len(toks) == 0 {
		return &Ref{Match: None}
	}
	switch hits := byName(figmaName, toks); len(hits) {
	case 0:
	case 1:
		t := hits[0]
		return &Ref{Match: ByName, Token: t.Qualified, File: t.File, Line: t.Line}
	default:
		return &Ref{Match: Ambiguous, Candidates: candidates(hits)}
	}
	segs := strings.Split(figmaName, "/")
	leaf := Words(segs[len(segs)-1])
	var hits []discover.Token
	for _, t := range toks {
		tw := Words(t.Name)
		if len(leaf) > 0 && len(leaf) <= len(tw) && equal(leaf, tw[len(tw)-len(leaf):]) {
			hits = append(hits, t)
		}
	}
	if len(hits) == 0 {
		return &Ref{Match: None}
	}
	return &Ref{Match: Ambiguous, Candidates: candidates(hits)}
}

// byName returns the tokens whose name words equal the longest possible
// suffix of the Figma style path's words ("Text/Title/S" -> titleSmall
// before small).
func byName(figmaName string, toks []discover.Token) []discover.Token {
	fw := Words(figmaName)
	best := 0
	var hits []discover.Token
	for _, t := range toks {
		tw := Words(t.Name)
		n := len(tw)
		if n == 0 || n > len(fw) || !equal(tw, fw[len(fw)-n:]) {
			continue
		}
		switch {
		case n > best:
			best, hits = n, []discover.Token{t}
		case n == best:
			hits = append(hits, t)
		}
	}
	return dropAliases(hits)
}

// dropAliases removes tokens that are aliases of another token in the list:
// an alias is the same token under a second name, not a second candidate.
func dropAliases(toks []discover.Token) []discover.Token {
	present := map[string]bool{}
	for _, t := range toks {
		present[t.Qualified] = true
	}
	var out []discover.Token
	for _, t := range toks {
		if t.AliasOf != "" && present[t.AliasOf] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func candidates(toks []discover.Token) []Candidate {
	var out []Candidate
	for _, t := range toks {
		out = append(out, Candidate{Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line})
	}
	return out
}

// SameValue compares canonical values. Type compares only the parts both
// sides state (SwiftUI fonts have no line height).
func SameValue(cat discover.Category, figmaValue, codeValue string) bool {
	if cat != discover.Type {
		return figmaValue == codeValue
	}
	f, c := strings.Split(figmaValue, "/"), strings.Split(codeValue, "/")
	if len(f) != 3 || len(c) != 3 {
		return false
	}
	compared := 0
	for i := range f {
		if f[i] == "-" || c[i] == "-" {
			continue
		}
		if f[i] != c[i] {
			return false
		}
		compared++
	}
	return compared > 0 && c[0] != "-"
}

// nearest returns the closest lower and higher token for numeric categories
// (by size for type). Colours have no order, so no nearest is offered.
func nearest(cat discover.Category, value string, toks []discover.Token) []Candidate {
	key := func(v string) (float64, bool) {
		if cat == discover.Type {
			v = strings.SplitN(v, "/", 2)[0]
		}
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	}
	if cat == discover.Colour {
		return nil
	}
	target, ok := key(value)
	if !ok {
		return nil
	}
	var lower, higher *discover.Token
	var lv, hv float64
	for i := range dropAliases(toks) {
		t := toks[i]
		v, ok := key(t.Value)
		if !ok {
			continue
		}
		if v < target && (lower == nil || v > lv) {
			lower, lv = &toks[i], v
		}
		if v > target && (higher == nil || v < hv) {
			higher, hv = &toks[i], v
		}
	}
	var out []Candidate
	for _, t := range []*discover.Token{lower, higher} {
		if t != nil {
			out = append(out, Candidate{Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line})
		}
	}
	return out
}

// sizeWords canonicalises T-shirt size abbreviations, the one abbreviation
// scheme Figma style names and code token names share.
var sizeWords = map[string]string{
	"xs": "extrasmall", "s": "small", "sm": "small", "m": "medium", "md": "medium",
	"l": "large", "lg": "large", "xl": "extralarge", "xxl": "2extralarge", "2xl": "2extralarge",
}

// Words splits a name into lowercase words on separators (/ . _ - space),
// case changes and letter/digit boundaries, with size words canonicalised.
func Words(s string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			w := strings.ToLower(string(cur))
			if c, ok := sizeWords[w]; ok {
				w = c
			}
			words = append(words, w)
			cur = nil
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case r == '/' || r == '.' || r == '_' || r == '-' || unicode.IsSpace(r):
			flush()
			continue
		case i > 0 && unicode.IsDigit(rs[i-1]) && unicode.IsLetter(r) && isSizeSuffix(rs, i):
			// "2XL" stays one size word
		case i > 0 && unicode.IsUpper(r) && (unicode.IsLower(rs[i-1]) || unicode.IsDigit(rs[i-1])):
			flush()
		case i > 0 && unicode.IsUpper(r) && i+1 < len(rs) && unicode.IsLower(rs[i+1]) && unicode.IsUpper(rs[i-1]):
			flush() // "XLTitle" -> XL Title
		case i > 0 && unicode.IsDigit(r) != unicode.IsDigit(rs[i-1]):
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// isSizeSuffix keeps "2xl" together as one size word.
func isSizeSuffix(rs []rune, i int) bool {
	rest := strings.ToLower(string(rs[i:]))
	return strings.HasPrefix(rest, "xl")
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
