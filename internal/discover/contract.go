package discover

import (
	"fmt"
	"sort"
	"strings"
)

// Source is one file a design-system contract names for a role.
type Source struct {
	Platform Platform
	Category Category
	Path     string // file to read
	Name     string // as reported: relative to the repository, else absolute
	Symbol   string // keep only declarations inside this symbol ("" = all)
}

// Contract is the design-system contract (plumb.toml) as discovery and
// matching use it.
type Contract struct {
	Sources []Source
	// Components maps a Figma component name or component key to the code
	// component per platform.
	Components map[string]map[Platform]string
	// Policy is the off-scale policy: "", "nearest+warn" or "error".
	Policy string
}

// Strict reports whether a category of a platform is resolved only against
// the files the contract names for it. Components are an inventory: a
// components role adds to the components found in the repository.
func (c *Contract) Strict(pl Platform, cat Category) bool {
	if c == nil || cat == Component {
		return false
	}
	for _, s := range c.Sources {
		if s.Platform == pl && s.Category == cat {
			return true
		}
	}
	return false
}

// accepts reports whether a token of category got belongs to a role of
// category want: a length role takes every length its file declares.
func accepts(want, got Category) bool {
	switch want {
	case Spacing, Radius, IconSize:
		return got == Spacing || got == Radius || got == Dimension || got == IconSize
	}
	return want == got
}

// inSymbol reports a token declared inside symbol (or named symbol).
func inSymbol(t Token, symbol string) bool {
	return symbol == "" || t.Qualified == symbol || t.Name == symbol || strings.HasPrefix(t.Qualified, symbol+".")
}

// Apply replaces the tokens of every category the contract configures with
// the tokens declared in its role files, recategorised to the role. Files
// are read per platform, so a Kotlin Multiplatform file can be an iOS role.
// A mapped code component that exists neither in the repository nor in a
// components role is an error.
func (r *Report) Apply(ct *Contract) error {
	r.Contract = ct
	if ct == nil {
		return nil
	}
	var added []Token
	var unresolved []Unresolved
	for _, pl := range []Platform{Android, IOS} {
		var srcs []Source
		for _, s := range ct.Sources {
			if s.Platform == pl {
				srcs = append(srcs, s)
			}
		}
		if len(srcs) == 0 {
			continue
		}
		c := &collector{role: true}
		read := map[string]bool{}
		for _, s := range srcs {
			if !read[s.Name] {
				read[s.Name] = true
				c.file(s.Name, s.Path, nil)
			}
		}
		for i := range c.tokens {
			c.tokens[i].Platform = pl
		}
		c.resolveAliases()
		var role []Token
		seen := map[string]bool{}
		for _, s := range srcs {
			for _, t := range c.tokens {
				if t.File != s.Name || !accepts(s.Category, t.Category) || !inSymbol(t, s.Symbol) {
					continue
				}
				t.Category = s.Category
				key := string(t.Category) + "\x00" + t.Qualified + "\x00" + t.Mode + "\x00" + t.File
				if !seen[key] {
					seen[key] = true
					role = append(role, t)
				}
			}
			for _, u := range c.unresolved {
				if u.File == s.Name && (u.Category == "" || accepts(s.Category, u.Category)) && inSymbol(Token{Name: u.Name}, s.Symbol) {
					u.Platform, u.Category = pl, s.Category
					unresolved = append(unresolved, u)
				}
			}
		}
		added = append(added, overridden(role)...)
	}

	// The role files win: discovered tokens of a configured category, and
	// discovered tokens a role file re-declares (on any platform: a Kotlin
	// Multiplatform file is shared with iOS), are dropped.
	declared := map[string]bool{}
	for _, t := range added {
		declared[t.File+"\x00"+fmt.Sprint(t.Line)+"\x00"+t.Qualified] = true
	}
	kept := r.Tokens[:0]
	for _, t := range r.Tokens {
		if ct.Strict(t.Platform, t.Category) || declared[t.File+"\x00"+fmt.Sprint(t.Line)+"\x00"+t.Qualified] {
			continue
		}
		kept = append(kept, t)
	}
	r.Tokens = append(kept, added...)
	keptU := r.Unresolved[:0]
	for _, u := range r.Unresolved {
		if !ct.Strict(u.Platform, u.Category) {
			keptU = append(keptU, u)
		}
	}
	r.Unresolved = append(keptU, unresolved...)
	sort.SliceStable(r.Tokens, func(i, j int) bool {
		a, b := r.Tokens[i], r.Tokens[j]
		if a.Platform != b.Platform {
			return a.Platform < b.Platform
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	r.summarize()

	var figmaNames []string
	for name := range ct.Components {
		figmaNames = append(figmaNames, name)
	}
	sort.Strings(figmaNames)
	for _, name := range figmaNames {
		for _, pl := range []Platform{Android, IOS} {
			code := ct.Components[name][pl]
			if code == "" {
				continue
			}
			found := false
			for _, t := range r.Tokens {
				if t.Platform == pl && t.Category == Component && (t.Name == code || t.Qualified == code) {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("components.%q: %s component %s is not found in the code or the components role", name, pl, code)
			}
		}
	}
	return nil
}

// overridden applies theme copies: a role a copy declares (`scheme.copy(
// primary = ...)`) replaces the same-named role of the same category and
// mode declared outside the copy, so a theme and its copy are one theme.
func overridden(toks []Token) []Token {
	copied := map[string]bool{}
	key := func(t Token) string { return string(t.Category) + "\x00" + t.Name + "\x00" + t.Mode }
	for _, t := range toks {
		if t.copied {
			copied[key(t)] = true
		}
	}
	var out []Token
	for _, t := range toks {
		if !t.copied && copied[key(t)] {
			continue
		}
		out = append(out, t)
	}
	return out
}
