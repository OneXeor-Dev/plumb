package check

import (
	"fmt"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/match"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

// iconRef is an icon referenced in code. An asset is a drawable or an
// asset-catalog image, named by its token; a platform icon comes with the
// platform (Compose Icons.*, SF Symbols) and is named as written.
type iconRef struct {
	name     string
	platform bool
	line     int
}

// iconRefs finds the icons a site references:
//
//	Android  R.drawable.x, Res.drawable.x (asset)   Icons.Filled.X (platform)
//	iOS      Image("x"), UIImage(named: "x"), image: "x" (asset)
//	         Image(.x) (asset, by the generated symbol)
//	         systemName: "x", systemImage: "x" (platform)
func iconRefs(s *Site, pl discover.Platform, assets []discover.Token) []iconRef {
	t := s.Toks
	var out []iconRef
	add := func(name string, platform bool, line int) {
		if name != "" {
			out = append(out, iconRef{name: name, platform: platform, line: line})
		}
	}
	for i := 0; i < len(t); i++ {
		switch pl {
		case discover.Android:
			if i+4 < len(t) && (t[i].Is("R") || t[i].Is("Res")) && t[i+1].Is(".") && t[i+2].Is("drawable") && t[i+3].Is(".") && t[i+4].Kind == source.Ident {
				add(t[i].Text+".drawable."+t[i+4].Text, false, t[i].Line)
				i += 4
			} else if t[i].Is("Icons") && (i == 0 || !t[i-1].Is(".")) {
				j := i
				for j+2 < len(t) && t[j+1].Is(".") && t[j+2].Kind == source.Ident {
					j += 2
				}
				if j > i {
					add(t[j].Text, true, t[i].Line)
				}
				i = j
			}
		case discover.IOS:
			switch {
			case i+2 < len(t) && (t[i].Is("Image") || t[i].Is("UIImage")) && t[i+1].Is("(") && t[i+2].Kind == source.String:
				add(assetName(t[i+2].Text), false, t[i].Line)
			case i+3 < len(t) && t[i].Is("Image") && t[i+1].Is("(") && t[i+2].Is(".") && t[i+3].Kind == source.Ident:
				add(generatedAsset(t[i+3].Text, assets), false, t[i].Line)
			case i+2 < len(t) && (t[i].Is("named") || t[i].Is("image")) && t[i+1].Is(":") && t[i+2].Kind == source.String:
				add(assetName(t[i+2].Text), false, t[i].Line)
			case i+2 < len(t) && (t[i].Is("systemName") || t[i].Is("systemImage")) && t[i+1].Is(":") && t[i+2].Kind == source.String:
				add(assetName(t[i+2].Text), true, t[i].Line)
			}
		}
	}
	return out
}

// assetName keeps a literal asset name; an interpolated one is not a name.
func assetName(s string) string {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return ""
		}
	}
	return s
}

// generatedAsset maps Xcode's generated image symbol (Image(.arrowBack)) to
// the one asset whose name has the same words.
func generatedAsset(symbol string, assets []discover.Token) string {
	hit := ""
	for _, a := range assets {
		if strings.Join(match.Words(a.Name), " ") == strings.Join(match.Words(symbol), " ") {
			if hit != "" {
				return ""
			}
			hit = a.Qualified
		}
	}
	return hit
}

// wantIcon is the icon an element should show on a platform.
type wantIcon struct {
	name     string // asset token, or platform icon name
	platform bool
}

// expectedIcon is the plan's icon (an asset token, else a platform icon
// name as written), or the asset matched by name.
func expectedIcon(p match.Prop, pl discover.Platform, assets []discover.Token) wantIcon {
	if name := p.Plan[pl]; name != "" {
		if t := lookup(name, assets); t != nil {
			return wantIcon{name: t.Qualified}
		}
		return wantIcon{name: name, platform: true}
	}
	if ref := p.Refs[pl]; ref != nil && ref.Match == match.ByName {
		return wantIcon{name: ref.Token}
	}
	return wantIcon{}
}

// sameIcon compares a reference with the expected icon. Platform icons
// compare by words on Android (Icons.Filled.ArrowBack = arrow_back), exactly
// on iOS (SF Symbol names).
func sameIcon(ref iconRef, want wantIcon, pl discover.Platform) bool {
	if ref.platform != want.platform {
		return false
	}
	if !want.platform {
		return ref.name == want.name
	}
	if pl == discover.Android {
		segs := strings.Split(want.name, ".")
		return strings.Join(match.Words(ref.name), " ") == strings.Join(match.Words(segs[len(segs)-1]), " ")
	}
	return ref.name == want.name
}

func (r *Result) icon(el *match.Element, p match.Prop, pl discover.Platform, s *Site, rep *discover.Report) (string, string, *Finding, actual) {
	assets := match.Tokens(rep, pl, discover.Icon)
	want := expectedIcon(p, pl, assets)
	if want.name == "" {
		return NotChecked, "no single code icon for " + p.Value + " (name it in the plan)", nil, actual{}
	}
	refs := iconRefs(s, pl, assets)
	for _, ref := range refs {
		if sameIcon(ref, want, pl) {
			return OK, "", nil, actual{}
		}
	}
	switch {
	case len(refs) == 0:
		return NotChecked, "no icon referenced in the anchored code", nil, actual{}
	case len(refs) > 1:
		return NotChecked, fmt.Sprintf("ambiguous site: %d icon references in the anchored code", len(refs)), nil, actual{}
	}
	ref := refs[0]
	if ref.platform != want.platform {
		return NotChecked, fmt.Sprintf("code uses %s, expected %s: one is a platform icon, the other an asset", ref.name, want.name), nil, actual{}
	}
	if owner, ok := r.icons[pl][s.Anchor][ref.name]; ok && owner != el.ID {
		return NotChecked, "the only icon in the anchored code belongs to element " + owner, nil, actual{}
	}
	return Failed, "", &Finding{Rule: WrongIcon, ElementID: el.ID, Path: el.Path, Prop: p.Prop.Prop, Platform: pl,
		Expected: Expected{Token: want.name, Value: p.Value},
		Actual:   Actual{Token: ref.name, File: s.File, Line: ref.line},
		Message:  fmt.Sprintf("uses icon %s, expected %s", ref.name, want.name)}, actual{}
}

// component is ok when the anchored code calls the expected component.
// Not calling it is not reported as a finding: the call may sit in a
// helper or arrive through a slot, which plumb cannot prove yet.
func (r *Result) component(el *match.Element, p match.Prop, pl discover.Platform, s *Site, rep *discover.Report) (string, string, *Finding, actual) {
	comps := match.Tokens(rep, pl, discover.Component)
	var want *discover.Token
	if name := p.Plan[pl]; name != "" {
		want = lookup(name, comps)
	} else if ref := p.Refs[pl]; ref != nil && (ref.Match == match.ByName || ref.Match == match.Mapped) {
		want = lookup(ref.Token, comps)
	}
	if want == nil {
		return NotChecked, "no single code component for " + p.Value, nil, actual{}
	}
	if _, symbol, ok := strings.Cut(s.Anchor, "#"); ok && symbol == want.Name {
		return OK, "", nil, actual{}
	}
	for _, t := range s.Toks {
		if t.Kind == source.Ident && t.Text == want.Name {
			return OK, "", nil, actual{}
		}
	}
	return NotChecked, want.Name + " is not called directly in the anchored code", nil, actual{}
}
