// Package discover finds the design system declared in a repository:
// text styles, colours, spacing and radius tokens for Android (Jetpack
// Compose and XML resources) and iOS (SwiftUI and asset catalogs). Nothing
// is configured; what cannot be evaluated is reported, never guessed.
package discover

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/source"
)

// Platform is the code platform a token belongs to.
type Platform string

// Platforms.
const (
	Android Platform = "android"
	IOS     Platform = "ios"
)

// Category is what a token describes.
type Category string

// Categories. Dimension is a length whose declaration does not say whether
// it is spacing or a radius; it is eligible for both.
const (
	Type      Category = "type"
	Colour    Category = "colour"
	Spacing   Category = "spacing"
	Radius    Category = "radius"
	Dimension Category = "dimension"
	Icon      Category = "icon"      // an image asset (drawable, image set, symbol set)
	Component Category = "component" // a composable or SwiftUI view; Value is empty
	// IconSize is a length a design-system contract declares as an icon
	// size: never a spacing or a radius.
	IconSize Category = "icon_size"
)

// Token is one design-system value declared in code.
type Token struct {
	Platform  Platform `json:"platform"`
	Category  Category `json:"category"`
	Name      string   `json:"name"`
	Qualified string   `json:"qualified"`
	Value     string   `json:"value"`
	Mode      string   `json:"mode,omitempty"` // "dark" for dark-scheme colours
	AliasOf   string   `json:"alias_of,omitempty"`
	File      string   `json:"file"`
	Line      int      `json:"line"`

	alias   string     // name of the token this one points to, before resolution
	overlay *typeParts // text style parts a `.copy(...)` changes on the alias target
	copied  bool       // declared by a theme copy (`scheme.copy(primary = ...)`)
}

// Unresolved is a declaration that looks like a token but whose value plumb
// cannot evaluate (computed, or an alias to something unknown).
type Unresolved struct {
	Platform Platform `json:"platform"`
	Category Category `json:"category,omitempty"`
	Name     string   `json:"name"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Reason   string   `json:"reason"`
}

// Entry is one row of the discovery summary.
type Entry struct {
	Platform Platform `json:"platform"`
	Category Category `json:"category"`
	Status   string   `json:"status"` // found, partial, none
	Count    int      `json:"count"`
	Files    []string `json:"files,omitempty"`
}

// Report is everything discovery found.
type Report struct {
	Platforms  []Platform   `json:"platforms"` // platforms with source files in the repo
	Tokens     []Token      `json:"tokens"`
	Unresolved []Unresolved `json:"unresolved"`
	Summary    []Entry      `json:"summary"`

	// Contract is the design-system contract applied to this report, nil
	// when there is none.
	Contract *Contract `json:"-"`
}

// SkipDir reports a directory of build output or dependency caches.
func SkipDir(name string) bool { return skipDirs[name] }

// skipDirs are build outputs and dependency caches; their files are not the
// project's own design system. Used only when the repo is not a git checkout.
var skipDirs = map[string]bool{
	".git": true, "build": true, ".gradle": true, "node_modules": true, "Pods": true,
	"DerivedData": true, ".build": true, ".idea": true, "Carthage": true,
}

// Repo discovers the design system under one or more roots: a design
// system is often split between an app and a shared library. Paths are
// relative to the first root; files of the other roots are reported as
// the root joined with the relative path.
func Repo(roots ...string) (*Report, error) {
	files, err := Files(roots...)
	if err != nil {
		return nil, err
	}
	c := &collector{}
	present := map[Platform]bool{}
	swiftIdents := map[string]bool{}
	for _, f := range files {
		switch {
		case strings.HasSuffix(f.Name, ".kt") || isValuesXML(f.Name):
			present[Android] = true
		case strings.HasSuffix(f.Name, ".swift"):
			present[IOS] = true
		}
		c.file(f.Name, f.Path, swiftIdents)
	}
	c.shareWithSwift(swiftIdents)
	c.resolveAliases()
	r := c.report()
	for _, p := range []Platform{Android, IOS} {
		if present[p] {
			r.Platforms = append(r.Platforms, p)
		}
	}
	if r.Platforms == nil {
		r.Platforms = []Platform{}
	}
	return r, nil
}

// file reads one source file by its kind: Kotlin, Swift, Android values,
// drawables and asset-catalog sets. Identifiers of Swift files are added to
// swiftIdents when it is not nil.
func (c *collector) file(name, path string, swiftIdents map[string]bool) {
	switch {
	case strings.HasSuffix(name, ".kt"):
		if src, err := os.ReadFile(path); err == nil {
			c.kotlin(name, string(src))
		}
	case strings.HasSuffix(name, ".swift"):
		if src, err := os.ReadFile(path); err == nil {
			c.swift(name, string(src))
			if swiftIdents != nil {
				for _, t := range source.Lex(string(src)) {
					if t.Kind == source.Ident {
						swiftIdents[t.Text] = true
					}
				}
			}
		}
	case isValuesXML(name):
		if src, err := os.ReadFile(path); err == nil {
			c.androidValues(name, src)
		}
	case isDrawable(name):
		c.androidDrawable(name, path)
	case isAssetSet(name):
		c.assetSet(name)
	case strings.HasSuffix(name, "/Contents.json") && strings.Contains(name, ".colorset/"):
		if src, err := os.ReadFile(path); err == nil {
			c.colorset(name, src)
		}
	}
}

// File is a source file plumb reads: Name as reported (relative to the
// first root, or joined with its own root for the others) and Path to read.
type File struct {
	Name string
	Path string
}

// Files lists the source files plumb reads under the roots: git-tracked and
// untracked-but-not-ignored files, minus test sources.
func Files(roots ...string) ([]File, error) {
	var out []File
	for i, root := range roots {
		all, err := listFiles(root)
		if err != nil {
			return nil, err
		}
		for _, rel := range all {
			if isTestSource(rel) {
				continue
			}
			name := rel
			if i > 0 {
				name = filepath.ToSlash(filepath.Join(root, rel))
			}
			out = append(out, File{Name: name, Path: filepath.Join(root, rel)})
		}
	}
	return out, nil
}

// listFiles returns repo-relative paths: tracked and untracked-but-not-ignored
// files of a git checkout, or a filtered walk otherwise.
func listFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard")
	if out, err := cmd.Output(); err == nil {
		var files []string
		for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if f != "" {
				files = append(files, filepath.ToSlash(f))
			}
		}
		sort.Strings(files)
		return files, nil
	}
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	return files, err
}

// isTestSource reports files of a test source set (Gradle/KMP `test`,
// `androidTest`, `commonTest`, ...; Xcode/SwiftPM `...Tests`). Test code
// is not the shared design system.
func isTestSource(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, p := range parts[:len(parts)-1] {
		if p == "test" || p == "tests" || strings.HasSuffix(p, "Test") || strings.HasSuffix(p, "Tests") {
			return true
		}
	}
	return false
}

// isCommonSource reports files of a Kotlin Multiplatform `commonMain`
// source set: code compiled for every target of the module.
func isCommonSource(rel string) bool {
	for _, p := range strings.Split(rel, "/") {
		if p == "commonMain" {
			return true
		}
	}
	return false
}

// shareWithSwift makes a Kotlin Multiplatform design system an iOS source
// too: a token declared in `commonMain` also counts for iOS when Swift code
// in the repo references the declaration that holds it (the object or
// factory function, or `<File>Kt` for a top-level declaration).
func (c *collector) shareWithSwift(swiftIdents map[string]bool) {
	for _, t := range c.tokens {
		if t.Platform != Android || !isCommonSource(t.File) || t.Category == Icon || t.Category == Component {
			continue
		}
		holder := strings.SplitN(t.Qualified, ".", 2)[0]
		if !strings.Contains(t.Qualified, ".") {
			holder = strings.TrimSuffix(filepath.Base(t.File), ".kt") + "Kt"
		}
		if swiftIdents[holder] {
			t.Platform = IOS
			c.tokens = append(c.tokens, t)
		}
	}
}

func isValuesXML(rel string) bool {
	dir := filepath.Base(filepath.Dir(rel))
	return strings.HasSuffix(rel, ".xml") && (dir == "values" || strings.HasPrefix(dir, "values-")) &&
		(strings.HasPrefix(rel, "res/") || strings.Contains(rel, "/res/"))
}

type collector struct {
	tokens     []Token
	unresolved []Unresolved
	// role is set while reading the files a contract names as a role: they
	// are the design system by declaration, so private declarations count
	// and theme copies (`base.copy(...)`) are followed.
	role bool
}

func (c *collector) add(t Token) { c.tokens = append(c.tokens, t) }

func (c *collector) skip(u Unresolved) { c.unresolved = append(c.unresolved, u) }

// resolveAliases gives every alias token the value of the token it names on
// the same platform (repeated until nothing changes, so chains resolve).
// An alias whose target is missing or ambiguous becomes unresolved.
func (c *collector) resolveAliases() {
	for changed := true; changed; {
		changed = false
		for i := range c.tokens {
			t := &c.tokens[i]
			if t.alias == "" {
				continue
			}
			var hits []*Token
			waiting := false
			for j := range c.tokens {
				o := &c.tokens[j]
				if j == i || o.Platform != t.Platform || (o.Name != t.alias && o.Qualified != t.alias) {
					continue
				}
				if o.alias == "" {
					hits = append(hits, o)
				} else {
					waiting = true
				}
			}
			if t.overlay != nil && waiting {
				continue // a copy waits until every same-named base is known
			}
			if len(hits) > 1 {
				// A light and a dark variant share a name: an alias in a
				// mode points to the target in the same mode.
				var same []*Token
				for _, h := range hits {
					if h.Mode == t.Mode {
						same = append(same, h)
					}
				}
				hits = same
			}
			if c.role && len(hits) > 1 && sameValues(hits) {
				hits = hits[:1] // one role declared by several themes alike
			}
			if len(hits) == 1 {
				t.Value, t.AliasOf, t.alias = hits[0].Value, hits[0].Qualified, ""
				if t.overlay != nil {
					// A copy is a token of its own, not an alias.
					t.Value, t.AliasOf, t.Category, t.overlay = t.overlay.apply(t.Value), "", Type, nil
				}
				if t.Category == "" || t.Category == Dimension {
					t.Category = hits[0].Category
				}
				changed = true
			}
		}
	}
	tokenFiles := map[string]bool{}
	for _, t := range c.tokens {
		if t.alias == "" {
			tokenFiles[t.File] = true
		}
	}
	kept := c.tokens[:0]
	for _, t := range c.tokens {
		if t.alias != "" {
			// `val enabled = flag` is not a token. An unresolved alias is only
			// reported where the same file declares real tokens.
			if !tokenFiles[t.File] {
				continue
			}
			c.skip(Unresolved{Platform: t.Platform, Category: t.Category, Name: t.Name, File: t.File, Line: t.Line,
				Reason: "alias to " + t.alias + " (not found or ambiguous)"})
			continue
		}
		kept = append(kept, t)
	}
	c.tokens = kept
}

func sameValues(toks []*Token) bool {
	for _, t := range toks[1:] {
		if t.Value != toks[0].Value || t.Category != toks[0].Category {
			return false
		}
	}
	return true
}

func (c *collector) report() *Report {
	sort.SliceStable(c.tokens, func(i, j int) bool {
		a, b := c.tokens[i], c.tokens[j]
		if a.Platform != b.Platform {
			return a.Platform < b.Platform
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	r := &Report{Tokens: c.tokens, Unresolved: c.unresolved}
	if r.Tokens == nil {
		r.Tokens = []Token{}
	}
	if r.Unresolved == nil {
		r.Unresolved = []Unresolved{}
	}
	r.summarize()
	return r
}

// summarize computes the per platform and category summary. The icon_size
// category appears only when a contract declares it.
func (r *Report) summarize() {
	cats := []Category{Type, Colour, Spacing, Radius, Dimension, Icon, Component}
	for _, t := range r.Tokens {
		if t.Category == IconSize {
			cats = append(cats, IconSize)
			break
		}
	}
	r.Summary = nil
	for _, p := range []Platform{Android, IOS} {
		for _, cat := range cats {
			e := Entry{Platform: p, Category: cat}
			files := map[string]bool{}
			for _, t := range r.Tokens {
				if t.Platform == p && t.Category == cat {
					e.Count++
					files[t.File] = true
				}
			}
			for f := range files {
				e.Files = append(e.Files, f)
			}
			sort.Strings(e.Files)
			partial := false
			for _, u := range r.Unresolved {
				if u.Platform == p && u.Category == cat {
					partial = true
				}
			}
			switch {
			case partial:
				e.Status = "partial"
			case e.Count > 0:
				e.Status = "found"
			default:
				e.Status = "none"
			}
			r.Summary = append(r.Summary, e)
		}
	}
}

// lengthCategory decides spacing vs radius for a length from words in the
// token name, then in the enclosing declarations, then in the file name.
// These are the English words platform APIs use for the two concepts
// (padding/spacing/margin; cornerRadius/RoundedCornerShape).
func lengthCategory(name string, scopes []string, file string) Category {
	sources := append([]string{name}, scopes...)
	sources = append(sources, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
	for _, s := range sources {
		w := strings.ToLower(s)
		for _, k := range []string{"radius", "radii", "corner", "shape", "round"} {
			if strings.Contains(w, k) {
				return Radius
			}
		}
		for _, k := range []string{"spacing", "space", "padding", "margin", "gap", "inset", "dimen"} {
			if strings.Contains(w, k) {
				return Spacing
			}
		}
	}
	return Dimension
}
