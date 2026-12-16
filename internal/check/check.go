// Package check verifies UI code against a plan: a matrix whose elements
// the caller has anchored to code. It reports only what it can prove; every
// element ends as ok, finding, or not checked with the reason.
package check

import (
	"fmt"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
)

// Rules.
const (
	PlanToken  = "PLAN_TOKEN"
	WrongIcon  = "WRONG_ICON"
	WrongToken = "WRONG_TOKEN"
	Literal    = "LITERAL"
	Parity     = "PARITY"
	// OffScale is a value no token of its role has, under the contract
	// policy "error", with no token chosen in the plan.
	OffScale = "OFF_SCALE"
)

// States of a checked property and of an element.
const (
	OK         = "ok"
	Failed     = "finding"
	NotChecked = "not-checked"
)

// Expected is the design side of a finding.
type Expected struct {
	Token      string   `json:"token,omitempty"`
	Value      string   `json:"value"`
	FigmaName  string   `json:"figma_name,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}

// Actual is the code side of a finding.
type Actual struct {
	Token string `json:"token,omitempty"`
	Value string `json:"value,omitempty"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
}

// Finding is a proven difference between the plan and the code.
type Finding struct {
	Rule      string            `json:"rule"`
	ElementID string            `json:"element_id"`
	Path      string            `json:"path"`
	Prop      string            `json:"prop"`
	Platform  discover.Platform `json:"platform"`
	Expected  Expected          `json:"expected"`
	Actual    Actual            `json:"actual"`
	Message   string            `json:"message"`
}

// Check is the outcome of one property on one platform.
type Check struct {
	ElementID string            `json:"element_id"`
	Prop      string            `json:"prop"`
	Platform  discover.Platform `json:"platform"`
	State     string            `json:"state"`
	Reason    string            `json:"reason,omitempty"`
}

// Summary counts elements by final state.
type Summary struct {
	Elements   int `json:"elements"`
	OK         int `json:"ok"`
	Findings   int `json:"findings"`
	NotChecked int `json:"not_checked"`
}

// Result is the outcome of a check.
type Result struct {
	Matrix   *match.Matrix
	Findings []Finding
	Checks   []Check
	States   map[string]string // element id -> final state
	Summary  Summary

	// icons maps platform -> anchor -> expected icon token -> element id,
	// for elements anchored explicitly.
	icons map[discover.Platform]map[string]map[string]string
}

// Run checks the plan's elements against the code under root. The values
// are matched again against the code as it is now; anchors and plan tokens
// come from the plan.
func Run(plan []match.Element, rep *discover.Report, roots ...string) (*Result, error) {
	src, err := load(roots)
	if err != nil {
		return nil, err
	}
	els := make([]figma.Element, len(plan))
	for i, e := range plan {
		els[i] = figma.Element{ID: e.ID, Path: e.Path, Kind: e.Kind, Text: e.Text, Props: []figma.Prop{}}
		for _, p := range e.Props {
			els[i].Props = append(els[i].Props, p.Prop)
		}
	}
	m := match.Build(els, rep)
	r := &Result{Matrix: m, Findings: []Finding{}, Checks: []Check{}, States: map[string]string{}}
	r.icons = map[discover.Platform]map[string]map[string]string{}
	for i := range m.Elements {
		el := &m.Elements[i]
		for j := range el.Props {
			el.Props[j].Plan = plan[i].Props[j].Plan
			if el.Props[j].Prop.Prop != "icon" {
				continue
			}
			for _, pl := range rep.Platforms {
				a := plan[i].Anchors[pl]
				if a == "" {
					continue
				}
				if e := expectedIcon(el.Props[j], pl, match.Tokens(rep, pl, discover.Icon)); e.name != "" {
					if r.icons[pl] == nil {
						r.icons[pl] = map[string]map[string]string{}
					}
					if r.icons[pl][a] == nil {
						r.icons[pl][a] = map[string]string{}
					}
					r.icons[pl][a][e.name] = el.ID
				}
			}
		}
	}
	for i := range m.Elements {
		if plan[i].NotBuilt != "" {
			r.notBuilt(&m.Elements[i], plan[i].NotBuilt, rep)
			continue
		}
		r.element(&m.Elements[i], plan[i].Anchors, rep, src)
	}
	return r, nil
}

// actual is what one platform's code uses for one property.
type actual struct {
	value string
	line  int
	set   bool
}

// notBuilt records every property of an element the plan marks not built as
// not checked, with the plan's reason.
func (r *Result) notBuilt(el *match.Element, reason string, rep *discover.Report) {
	for _, p := range el.Props {
		for _, pl := range rep.Platforms {
			r.Checks = append(r.Checks, Check{ElementID: el.ID, Prop: p.Prop.Prop, Platform: pl, State: NotChecked, Reason: "not built: " + reason})
		}
	}
	r.States[el.ID] = NotChecked
	r.Summary.Elements++
	r.Summary.NotChecked++
}

func (r *Result) element(el *match.Element, anchors map[discover.Platform]string, rep *discover.Report, src *code) {
	sites := map[discover.Platform]*Site{}
	reasons := map[discover.Platform]string{}
	for _, pl := range rep.Platforms {
		switch a := anchors[pl]; {
		case a != "":
			s, err := src.symbolSite(a)
			if err != nil {
				reasons[pl] = err.Error()
			} else {
				sites[pl], el.Anchors[pl] = s, a
			}
		case el.Kind == figma.KindText && el.Text != "":
			s, why := src.textSite(pl, el.Text)
			if s != nil {
				sites[pl], el.Anchors[pl] = s, s.Anchor
			} else {
				reasons[pl] = "unanchored: " + why
			}
		default:
			reasons[pl] = "unanchored"
		}
	}

	state := NotChecked
	for _, p := range el.Props {
		cat := match.Category(p.Prop.Prop)
		acts := map[discover.Platform]actual{}
		failed := false
		for _, pl := range rep.Platforms {
			c := Check{ElementID: el.ID, Prop: p.Prop.Prop, Platform: pl}
			var f *Finding
			var a actual
			if cat == "" {
				c.State, c.Reason = NotChecked, "property not checked in this version"
			} else if s := sites[pl]; s == nil {
				c.State, c.Reason = NotChecked, reasons[pl]
			} else {
				c.State, c.Reason, f, a = r.prop(el, p, cat, pl, s, rep)
			}
			if pf := planFinding(el, p, cat, pl, rep); pf != nil {
				r.Findings = append(r.Findings, *pf)
				c.State, c.Reason = Failed, ""
			}
			if of := offScaleFinding(el, p, cat, pl, rep); of != nil {
				r.Findings = append(r.Findings, *of)
				c.State, c.Reason = Failed, ""
			}
			if f != nil {
				r.add(*f)
			}
			if c.State == Failed {
				failed = true
			}
			acts[pl] = a
			r.Checks = append(r.Checks, c)
			state = worse(state, c.State)
		}
		if a, i := acts[discover.Android], acts[discover.IOS]; !failed && cat != discover.Icon && cat != discover.Component && a.set && i.set && !match.SameValue(cat, a.value, i.value) && !match.SameValue(cat, i.value, a.value) {
			r.Findings = append(r.Findings, Finding{Rule: Parity, ElementID: el.ID, Path: el.Path, Prop: p.Prop.Prop, Platform: discover.IOS,
				Expected: Expected{Value: a.value}, Actual: Actual{Value: i.value, File: sites[discover.IOS].File, Line: i.line},
				Message: fmt.Sprintf("Android uses %s, iOS uses %s", a.value, i.value)})
			state = Failed
		}
	}
	r.States[el.ID] = state
	r.Summary.Elements++
	switch state {
	case OK:
		r.Summary.OK++
	case Failed:
		r.Summary.Findings++
	default:
		r.Summary.NotChecked++
	}
}

// add records a finding. One padding usage that is wrong for several sides
// is one finding on "padding", not one per side.
func (r *Result) add(f Finding) {
	if strings.HasPrefix(f.Prop, "padding") {
		for i := range r.Findings {
			o := &r.Findings[i]
			if strings.HasPrefix(o.Prop, "padding") && o.ElementID == f.ElementID && o.Platform == f.Platform && o.Rule == f.Rule && o.Message == f.Message {
				o.Prop = "padding"
				return
			}
		}
	}
	r.Findings = append(r.Findings, f)
}

func worse(a, b string) string {
	rank := map[string]int{NotChecked: 0, OK: 1, Failed: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// expected returns the token the code should use: the plan's, else the
// matched one ("" when the match is not one token).
func expected(p match.Prop, pl discover.Platform, toks []discover.Token) *discover.Token {
	if name := p.Plan[pl]; name != "" {
		return lookup(name, toks)
	}
	if ref := p.Refs[pl]; ref != nil && (ref.Match == match.ByName || ref.Match == match.ByValue || ref.Match == match.Nearest) {
		return lookup(ref.Token, toks)
	}
	return nil
}

// offScaleFinding reports a value off the scale of a contract role under the
// policy "error", unless the plan chose a token for it.
func offScaleFinding(el *match.Element, p match.Prop, cat discover.Category, pl discover.Platform, rep *discover.Report) *Finding {
	ref := p.Refs[pl]
	if ref == nil || ref.Match != match.OffScale || p.Plan[pl] != "" || rep.Contract == nil || rep.Contract.Policy != "error" || !rep.Contract.Strict(pl, cat) {
		return nil
	}
	return &Finding{Rule: OffScale, ElementID: el.ID, Path: el.Path, Prop: p.Prop.Prop, Platform: pl,
		Expected: Expected{Value: p.Value, FigmaName: p.FigmaName},
		Message:  fmt.Sprintf("no %s token has the Figma value %s (policy error)", cat, p.Value)}
}

// lookup finds a token by qualified name, or by plain name when unique.
func lookup(name string, toks []discover.Token) *discover.Token {
	var hits []*discover.Token
	for i := range toks {
		if toks[i].Qualified == name {
			return &toks[i]
		}
		if toks[i].Name == name {
			hits = append(hits, &toks[i])
		}
	}
	if len(hits) == 1 {
		return hits[0]
	}
	return nil
}

// planLookup finds the token a plan names. A dotted name that is no token's
// qualified name (a theme accessor: RedesignExtendedColors.warningContainer,
// theme.colors.onSurface) falls back to its last part, the role; when several
// themes (brands) declare that role, the one with Figma's value wins, else any
// of them when they all hold the same value.
func planLookup(name string, cat discover.Category, figma string, toks []discover.Token) *discover.Token {
	if t := lookup(name, toks); t != nil {
		return t
	}
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return nil
	}
	var hits []*discover.Token
	for k := range toks {
		if toks[k].Name == name[i+1:] {
			hits = append(hits, &toks[k])
		}
	}
	if len(hits) == 0 {
		return nil
	}
	for _, h := range hits {
		if match.SameValue(cat, figma, h.Value) {
			return h
		}
	}
	for _, h := range hits[1:] {
		if h.Value != hits[0].Value {
			return nil
		}
	}
	return hits[0]
}

// planFinding checks a plan row: the token must exist, and must not have
// another value than Figma's while a token with Figma's value exists.
func planFinding(el *match.Element, p match.Prop, cat discover.Category, pl discover.Platform, rep *discover.Report) *Finding {
	name := p.Plan[pl]
	if name == "" || cat == "" || cat == discover.Icon || cat == discover.Component {
		return nil // an icon plan may name a platform icon; checked by the icon rule
	}
	toks := match.Tokens(rep, pl, cat)
	f := &Finding{Rule: PlanToken, ElementID: el.ID, Path: el.Path, Prop: p.Prop.Prop, Platform: pl,
		Expected: Expected{Value: p.Value, FigmaName: p.FigmaName}, Actual: Actual{Token: name}}
	t := planLookup(name, cat, p.Value, toks)
	if t == nil {
		f.Message = "the plan names " + name + ", which is not a " + string(cat) + " token on " + string(pl)
		return f
	}
	ref := p.Refs[pl]
	if ref != nil && (ref.Match == match.ByName || ref.Match == match.ByValue) && !sameToken(t, ref.Token, toks) && !match.SameValue(cat, p.Value, t.Value) {
		f.Expected.Token = ref.Token
		f.Actual = Actual{Token: t.Qualified, Value: t.Value, File: t.File, Line: t.Line}
		f.Message = fmt.Sprintf("the plan names %s (%s), but %s has the Figma value %s", t.Qualified, t.Value, ref.Token, p.Value)
		return f
	}
	return nil
}

// sameToken reports whether t is the token named q or an alias of it (or
// both alias the same token).
func sameToken(t *discover.Token, q string, toks []discover.Token) bool {
	if t.Qualified == q || t.AliasOf == q {
		return true
	}
	o := lookup(q, toks)
	return o != nil && (o.AliasOf == t.Qualified || (o.AliasOf != "" && o.AliasOf == t.AliasOf))
}

// prop checks one property on one platform against its site.
func (r *Result) prop(el *match.Element, p match.Prop, cat discover.Category, pl discover.Platform, s *Site, rep *discover.Report) (string, string, *Finding, actual) {
	switch cat {
	case discover.Icon:
		return r.icon(el, p, pl, s, rep)
	case discover.Component:
		return r.component(el, p, pl, s, rep)
	}
	kind := usageKind(p.Prop.Prop, el.Kind)
	if kind == "" {
		return NotChecked, "property not checked in this version", nil, actual{}
	}
	us := usages(s, kind, pl)
	switch {
	case len(us) == 0:
		return NotChecked, "no " + kind + " set in the anchored code", nil, actual{}
	case len(us) > 1:
		return NotChecked, fmt.Sprintf("ambiguous site: %d %s usages in the anchored code", len(us), kind), nil, actual{}
	}
	u := us[0]
	var v value
	for i, e := range u.Values {
		ev := eval(e)
		if i > 0 && (ev.literal != v.literal || strings.Join(ev.ref, ".") != strings.Join(v.ref, ".")) {
			return NotChecked, "different " + kind + " per side in code", nil, actual{}
		}
		v = ev
	}
	toks := match.Tokens(rep, pl, cat)
	exp := expected(p, pl, toks)
	ref := p.Refs[pl]
	f := &Finding{ElementID: el.ID, Path: el.Path, Prop: p.Prop.Prop, Platform: pl,
		Expected: Expected{Value: p.Value, FigmaName: p.FigmaName}, Actual: Actual{File: s.File, Line: u.Line}}
	if exp != nil {
		f.Expected.Token = exp.Qualified
	} else if ref != nil && ref.Match == match.Ambiguous {
		for _, c := range ref.Candidates {
			f.Expected.Candidates = append(f.Expected.Candidates, c.Token)
		}
	}

	switch {
	case v.ref != nil:
		t := resolveRef(v.ref, toks)
		if t == nil {
			return NotChecked, strings.Join(v.ref, ".") + " is not a known " + string(cat) + " token", nil, actual{}
		}
		a := actual{value: t.Value, line: u.Line, set: true}
		f.Actual.Token, f.Actual.Value = t.Qualified, t.Value
		switch {
		case exp != nil && sameToken(t, exp.Qualified, toks):
			return OK, "", nil, a
		case exp != nil:
			f.Rule, f.Message = WrongToken, fmt.Sprintf("uses %s (%s), expected %s (%s)", t.Qualified, t.Value, exp.Qualified, exp.Value)
			return Failed, "", f, a
		case ref != nil && ref.Match == match.Ambiguous:
			if match.SameValue(cat, p.Value, t.Value) {
				return OK, "", nil, a
			}
			f.Rule, f.Message = WrongToken, fmt.Sprintf("uses %s (%s), expected one of %s", t.Qualified, t.Value, strings.Join(f.Expected.Candidates, ", "))
			return Failed, "", f, a
		default:
			return NotChecked, "no token has the Figma value " + p.Value, nil, a
		}
	case v.literal != "":
		a := actual{value: v.literal, line: u.Line, set: true}
		f.Actual.Value = v.literal
		switch {
		case exp != nil:
			f.Rule, f.Message = Literal, fmt.Sprintf("uses the literal %s, expected %s (%s)", v.literal, exp.Qualified, exp.Value)
			return Failed, "", f, a
		case ref != nil && ref.Match == match.Ambiguous:
			f.Rule, f.Message = Literal, fmt.Sprintf("uses the literal %s, expected one of %s", v.literal, strings.Join(f.Expected.Candidates, ", "))
			return Failed, "", f, a
		case match.SameValue(cat, p.Value, v.literal):
			return OK, "", nil, a
		default:
			f.Rule, f.Message = Literal, fmt.Sprintf("uses the literal %s, Figma has %s", v.literal, p.Value)
			return Failed, "", f, a
		}
	}
	return NotChecked, kind + " value is computed", nil, actual{}
}

// usageKind maps a Figma property to where code sets it.
func usageKind(prop string, kind figma.Kind) string {
	switch {
	case prop == "type":
		return useFont
	case prop == "fill" && kind == figma.KindText:
		return useTextColour
	case prop == "fill":
		return useBackground
	case strings.HasPrefix(prop, "padding_"):
		return usePadding
	case prop == "gap":
		return useGap
	case prop == "radius":
		return useRadius
	}
	return ""
}

// resolveRef finds the token a dotted reference names: tokens whose name is
// the last part; several are narrowed to those whose qualified name is a
// suffix of the reference. Theme accessors (MaterialTheme.typography.x)
// resolve by the last part when it is unique.
func resolveRef(ref []string, toks []discover.Token) *discover.Token {
	last := ref[len(ref)-1]
	var hits []*discover.Token
	for i := range toks {
		if toks[i].Name == last || toks[i].Qualified == last {
			hits = append(hits, &toks[i])
		}
	}
	if len(hits) > 1 {
		full := strings.Join(ref, ".")
		var narrowed []*discover.Token
		for _, h := range hits {
			if full == h.Qualified || strings.HasSuffix(full, "."+h.Qualified) {
				narrowed = append(narrowed, h)
			}
		}
		hits = narrowed
	}
	if len(hits) == 1 {
		return hits[0]
	}
	return nil
}
