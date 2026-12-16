// Package config reads the optional design-system contract (plumb.toml):
// which source files hold each role of the design system per platform,
// which code component draws each Figma component, and what to do with a
// value the design system lacks. Without a config plumb discovers
// everything itself.
package config

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/discover"
)

// FileName is the config looked up at the root of the first repository.
const FileName = "plumb.toml"

// Off-scale policies.
const (
	// OffScaleQuestion is the behaviour without a policy: a value with no
	// token is off-scale and asked about.
	OffScaleQuestion = ""
	// OffScaleNearest maps a value with no token to the nearest token of
	// the same role and reports it as a warning.
	OffScaleNearest = "nearest+warn"
	// OffScaleError keeps the value off-scale and makes check fail on it.
	OffScaleError = "error"
)

// roles maps a config role name to the token category it holds.
var roles = map[string]discover.Category{
	"color":      discover.Colour,
	"typography": discover.Type,
	"spacing":    discover.Spacing,
	"radius":     discover.Radius,
	"icon_size":  discover.IconSize,
	"icons":      discover.Icon,
	"components": discover.Component,
}

// Role is one configured role of one platform: the patterns of its files.
type Role struct {
	Platform discover.Platform
	Name     string
	Category discover.Category
	Patterns []string
}

// Component maps a Figma component (by name or component key) to the code
// component per platform.
type Component struct {
	Figma string
	Code  map[discover.Platform]string
}

// Config is a parsed plumb.toml.
type Config struct {
	Path       string
	Roles      []Role
	Components []Component
	OffScale   string
}

// Find returns the config at the root of the repository, or "" when there
// is none.
func Find(root string) string {
	p := filepath.Join(root, FileName)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

// Load reads and validates a config file. Unknown tables, roles, platforms
// and policies are errors: a typo must not silently fall back to discovery.
func Load(p string) (*Config, error) {
	src, err := os.ReadFile(expandHome(p))
	if err != nil {
		return nil, err
	}
	doc, err := parseTOML(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	c := &Config{Path: p}
	fail := func(format string, args ...any) (*Config, error) {
		return nil, fmt.Errorf("%s: %s", p, fmt.Sprintf(format, args...))
	}
	for _, top := range sortedKeys(doc) {
		v := doc[top]
		switch top {
		case "roles":
			byPlatform, ok := v.(map[string]any)
			if !ok {
				return fail("roles must be a table")
			}
			for _, pl := range sortedKeys(byPlatform) {
				platform := discover.Platform(pl)
				if platform != discover.Android && platform != discover.IOS {
					return fail("unknown platform roles.%s (android, ios)", pl)
				}
				rs, ok := byPlatform[pl].(map[string]any)
				if !ok {
					return fail("roles.%s must be a table", pl)
				}
				for _, name := range sortedKeys(rs) {
					cat, ok := roles[name]
					if !ok {
						return fail("unknown role roles.%s.%s (%s)", pl, name, strings.Join(sortedKeys(roles), ", "))
					}
					pats, err := stringList(rs[name])
					if err != nil || len(pats) == 0 {
						return fail("roles.%s.%s must be a non-empty list of paths", pl, name)
					}
					c.Roles = append(c.Roles, Role{Platform: platform, Name: name, Category: cat, Patterns: pats})
				}
			}
		case "components":
			comps, ok := v.(map[string]any)
			if !ok {
				return fail("components must be a table")
			}
			for _, figma := range sortedKeys(comps) {
				byPlatform, ok := comps[figma].(map[string]any)
				if !ok {
					return fail("components.%q must be an inline table { android = \"...\", ios = \"...\" }", figma)
				}
				comp := Component{Figma: figma, Code: map[discover.Platform]string{}}
				for _, pl := range sortedKeys(byPlatform) {
					platform := discover.Platform(pl)
					name, ok := byPlatform[pl].(string)
					if (platform != discover.Android && platform != discover.IOS) || !ok || name == "" {
						return fail("components.%q.%s: expected android or ios with a component name", figma, pl)
					}
					comp.Code[platform] = name
				}
				c.Components = append(c.Components, comp)
			}
		case "policy":
			pol, ok := v.(map[string]any)
			if !ok {
				return fail("policy must be a table")
			}
			for _, k := range sortedKeys(pol) {
				s, _ := pol[k].(string)
				switch {
				case k == "off_scale" && (s == OffScaleNearest || s == OffScaleError):
					c.OffScale = s
				case k == "off_scale":
					return fail("policy.off_scale must be %q or %q", OffScaleNearest, OffScaleError)
				default:
					return fail("unknown policy.%s", k)
				}
			}
		default:
			return fail("unknown table %s (roles, components, policy)", top)
		}
	}
	return c, nil
}

// Contract resolves the role patterns against the repository root (relative
// patterns are relative to it) into the files discovery reads. A pattern
// that matches no file is an error naming it.
func (c *Config) Contract(root string) (*discover.Contract, error) {
	ct := &discover.Contract{Policy: c.OffScale, Components: map[string]map[discover.Platform]string{}}
	for _, r := range c.Roles {
		for _, pat := range r.Patterns {
			files, symbol, err := Resolve(root, pat)
			if err != nil {
				return nil, fmt.Errorf("%s: roles.%s.%s: %w", c.Path, r.Platform, r.Name, err)
			}
			for _, f := range files {
				ct.Sources = append(ct.Sources, discover.Source{Platform: r.Platform, Category: r.Category,
					Path: f, Name: display(root, f, isRelative(pat)), Symbol: symbol})
			}
		}
	}
	for _, comp := range c.Components {
		ct.Components[comp.Figma] = comp.Code
	}
	return ct, nil
}

// Resolve expands one pattern: `~/` is the home directory, a relative path
// is relative to root, `*`, `?`, `[...]` match within a path segment and
// `**` matches any number of directories. A directory stands for every file
// under it. A `#Symbol` suffix keeps only the declarations inside Symbol.
func Resolve(root, pattern string) ([]string, string, error) {
	pat, symbol := pattern, ""
	if i := strings.LastIndex(pat, "#"); i >= 0 && !strings.ContainsAny(pat[i+1:], `/\`) {
		pat, symbol = pat[:i], pat[i+1:]
	}
	pat = expandHome(pat)
	if !filepath.IsAbs(pat) {
		pat = filepath.Join(root, pat)
	}
	pat = filepath.ToSlash(filepath.Clean(pat))
	var files []string
	if !strings.ContainsAny(pat, "*?[") {
		st, err := os.Stat(pat)
		if err != nil {
			return nil, "", fmt.Errorf("%s matches nothing", pattern)
		}
		if !st.IsDir() {
			return []string{filepath.FromSlash(pat)}, symbol, nil
		}
		files = walk(pat, func(string) bool { return true })
	} else {
		segs := strings.Split(pat, "/")
		base := 0
		for base < len(segs) && !strings.ContainsAny(segs[base], "*?[") {
			base++
		}
		dir := strings.Join(segs[:base], "/")
		if dir == "" {
			dir = "/"
		}
		rest := segs[base:]
		files = walk(dir, func(rel string) bool { return globMatch(rest, strings.Split(rel, "/")) })
	}
	if len(files) == 0 {
		return nil, "", fmt.Errorf("%s matches nothing", pattern)
	}
	return files, symbol, nil
}

// walk lists the files under dir whose path relative to dir is accepted,
// skipping build output and VCS directories.
func walk(dir string, accept func(rel string) bool) []string {
	var out []string
	_ = filepath.WalkDir(filepath.FromSlash(dir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != filepath.FromSlash(dir) && discover.SkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(filepath.FromSlash(dir), p)
		if err == nil && accept(filepath.ToSlash(rel)) {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// globMatch matches path segments against pattern segments; "**" matches
// zero or more segments.
func globMatch(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if globMatch(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], segs[0])
	return err == nil && ok && globMatch(pat[1:], segs[1:])
}

// display is how a role file is reported: relative to the repository when
// inside it or named by a relative pattern, else its absolute path.
func display(root, file string, relative bool) string {
	absRoot, err1 := filepath.Abs(root)
	absFile, err2 := filepath.Abs(file)
	if err1 != nil || err2 != nil {
		return filepath.ToSlash(file)
	}
	rel, err := filepath.Rel(absRoot, absFile)
	if err == nil && (relative || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(absFile)
}

func isRelative(pattern string) bool {
	return !filepath.IsAbs(pattern) && pattern != "~" && !strings.HasPrefix(pattern, "~/")
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

func stringList(v any) ([]string, error) {
	switch v := v.(type) {
	case string:
		return []string{v}, nil
	case []any:
		var out []string
		for _, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("not a string")
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, fmt.Errorf("not a list")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
