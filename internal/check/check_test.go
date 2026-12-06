package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

const fixture = "../../testdata/projects/checked"

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		write(t, to, rel, string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func plan(t *testing.T) []match.Element {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/plans/card.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Elements []match.Element `json:"elements"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Elements
}

func run(t *testing.T, root string, els []match.Element) *Result {
	t.Helper()
	rep, err := discover.Repo(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(els, rep, root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type key struct {
	rule, id, prop string
	pl             discover.Platform
}

func keys(fs []Finding) []key {
	var out []key
	for _, f := range fs {
		out = append(out, key{f.Rule, f.ElementID, f.Prop, f.Platform})
	}
	return out
}

func TestSeededDefectsFound(t *testing.T) {
	r := run(t, fixture, plan(t))
	want := []key{
		{Literal, "1:10", "padding", discover.IOS},
		{Literal, "1:10", "gap", discover.Android},
		{WrongToken, "1:12", "type", discover.Android},
		{Parity, "1:14", "type", discover.IOS},
	}
	if got := keys(r.Findings); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings:\n got %v\nwant %v", got, want)
	}
	if r.Summary != (Summary{Elements: 6, OK: 0, Findings: 3, NotChecked: 3}) {
		t.Fatalf("summary = %+v", r.Summary)
	}
}

func TestCleanCodeHasNoFindings(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture, root)
	write(t, root, "android/ui/src/main/java/app/screen/AccountCard.kt", `@Composable
fun AccountCard() {
    Column(
        modifier = Modifier.clip(Shapes.card).background(SurfaceRaised).padding(Spacing.md),
        verticalArrangement = Arrangement.spacedBy(Spacing.sm),
    ) {
        Text("Account", style = AppTypography.titleSmall)
        Text(stringResource(R.string.edit), style = MaterialTheme.typography.labelLarge, color = colorResource(R.color.brand_primary))
    }
}
`)
	write(t, root, "ios/App/AccountCard.swift", `struct AccountCard: View {
    var body: some View {
        VStack(spacing: Spacing.sm) {
            Text("Account").font(.titleSmall)
        }
        .padding(Spacing.md)
        .background(Color.surfaceRaised)
        .cornerRadius(Radius.card)
    }
}
`)
	r := run(t, root, plan(t))
	if len(r.Findings) != 0 {
		t.Fatalf("findings on clean code: %+v", r.Findings)
	}
	if r.States["1:10"] != OK || r.States["1:12"] != OK {
		t.Fatalf("states = %v", r.States)
	}
}

func repo(t *testing.T, files map[string]string) string {
	root := t.TempDir()
	for rel, body := range files {
		write(t, root, rel, body)
	}
	return root
}

func gapElement(anchor string, plan map[discover.Platform]string) []match.Element {
	return []match.Element{{ID: "1", Path: "Row", Kind: "container", Anchors: map[discover.Platform]string{discover.Android: anchor},
		Props: []match.Prop{{Prop: figmaProp("gap", "12"), Plan: plan}}}}
}

const spacing = "object Spacing {\n val md = 12.dp\n val lg = 16.dp\n val edge = md\n}\n"

func TestAmbiguousSiteIsNotChecked(t *testing.T) {
	root := repo(t, map[string]string{
		"S.kt":   spacing,
		"Row.kt": "@Composable\nfun Row() {\n Column(verticalArrangement = Arrangement.spacedBy(Spacing.lg)) {}\n Column(verticalArrangement = Arrangement.spacedBy(Spacing.md)) {}\n}\n",
	})
	r := run(t, root, gapElement("Row.kt#Row", nil))
	if len(r.Findings) != 0 || r.Checks[0].State != NotChecked || r.Checks[0].Reason != "ambiguous site: 2 gap usages in the anchored code" {
		t.Fatalf("findings=%+v checks=%+v", r.Findings, r.Checks)
	}
}

func TestAliasOfExpectedTokenIsOK(t *testing.T) {
	root := repo(t, map[string]string{
		"S.kt":   spacing,
		"Row.kt": "@Composable\nfun Row() {\n Column(verticalArrangement = Arrangement.spacedBy(Spacing.edge)) {}\n}\n",
	})
	r := run(t, root, gapElement("Row.kt#Row", nil))
	if len(r.Findings) != 0 || r.Checks[0].State != OK {
		t.Fatalf("findings=%+v checks=%+v", r.Findings, r.Checks)
	}
}

func TestPlanToken(t *testing.T) {
	root := repo(t, map[string]string{
		"S.kt":   spacing,
		"Row.kt": "@Composable\nfun Row() {\n Column(verticalArrangement = Arrangement.spacedBy(Spacing.lg)) {}\n}\n",
	})
	r := run(t, root, gapElement("Row.kt#Row", map[discover.Platform]string{discover.Android: "Spacing.lg"}))
	if got := keys(r.Findings); !reflect.DeepEqual(got, []key{{PlanToken, "1", "gap", discover.Android}}) {
		t.Fatalf("plan with another value than an exact token: %+v", r.Findings)
	}
	r = run(t, root, gapElement("Row.kt#Row", map[discover.Platform]string{discover.Android: "Spacing.nope"}))
	if len(r.Findings) == 0 || r.Findings[0].Rule != PlanToken {
		t.Fatalf("unknown plan token: %+v", r.Findings)
	}
}

func TestMissingAnchorIsNotChecked(t *testing.T) {
	root := repo(t, map[string]string{"S.kt": spacing})
	r := run(t, root, gapElement("Nope.kt#Row", nil))
	if len(r.Findings) != 0 || r.Checks[0].State != NotChecked || r.Checks[0].Reason == "" {
		t.Fatalf("checks = %+v", r.Checks)
	}
}

func TestTextUsedTwiceHasNoSite(t *testing.T) {
	c := &code{root: repo(t, map[string]string{
		"A.kt": "@Composable\nfun A() { Text(\"Hi\") }\n@Preview\n@Composable\nfun P() { Text(\"Hi\") }\n",
	})}
	c.files = map[discover.Platform][]string{discover.Android: {"A.kt"}}
	c.lexed = map[string][]source.Token{}
	if s, why := c.textSite(discover.Android, "Hi"); s != nil || why != "text used in 2 places" {
		t.Fatalf("site=%v why=%q", s, why)
	}
}

func TestEnclosingCallClimbsHelpersAndKeepsModifiers(t *testing.T) {
	toks := source.Lex(`Text(stringResource(R.string.edit), style = X)` + "\n" + `Text("k").font(.x).padding(4)`)
	at := func(text string) int {
		for i, tk := range toks {
			if tk.Text == text {
				return i
			}
		}
		return -1
	}
	s, e, ok := enclosingCall(toks, at("edit"))
	if !ok || toks[s].Text != "Text" || !toks[e-1].Is("X") {
		t.Fatalf("compose site %d..%d", s, e)
	}
	s, e, ok = enclosingCall(toks, at("k"))
	if !ok || toks[s].Text != "Text" || toks[e].Text != ")" || toks[e-1].Text != "4" {
		t.Fatalf("swift site %d..%d", s, e)
	}
	block := source.Lex("Column {\n \"Hi\"\n}")
	if _, _, ok := enclosingCall(block, 2); ok {
		t.Fatal("a string in a block is not a call argument")
	}
}

func TestEval(t *testing.T) {
	cases := map[string]value{
		"Spacing.md":                       {ref: []string{"Spacing", "md"}},
		".titleSmall":                      {ref: []string{"titleSmall"}},
		"colorResource(R.color.brand)":     {ref: []string{"R", "color", "brand"}},
		`Color("Surface")`:                 {ref: []string{"Surface"}},
		"12.dp":                            {literal: "12"},
		"12":                               {literal: "12"},
		"Color(0xFF112233)":                {literal: "#112233FF"},
		"Spacing.md * 2":                   {},
		"AppTypography.titleSmall.copy(x)": {},
	}
	for in, want := range cases {
		if got := eval(source.Lex(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("eval(%q) = %+v, want %+v", in, got, want)
		}
	}
}

func TestResolveRefNarrowsBySuffix(t *testing.T) {
	toks := []discover.Token{{Name: "md", Qualified: "Spacing.md"}, {Name: "md", Qualified: "Inset.md"}}
	if got := resolveRef([]string{"Spacing", "md"}, toks); got == nil || got.Qualified != "Spacing.md" {
		t.Fatalf("got %+v", got)
	}
	if got := resolveRef([]string{"md"}, toks); got != nil {
		t.Fatalf("bare md is ambiguous, got %+v", got)
	}
}

func TestSwiftEdgeSetsAreNotValues(t *testing.T) {
	toks := source.Lex(`Text("x").padding(.horizontal, Spacing.md)`)
	us := usages(&Site{Toks: toks}, usePadding, discover.IOS)
	if len(us) != 1 || len(us[0].Values) != 1 || !reflect.DeepEqual(eval(us[0].Values[0]).ref, []string{"Spacing", "md"}) {
		t.Fatalf("usages = %+v", us)
	}
}

func figmaProp(name, v string) figma.Prop { return figma.Prop{Prop: name, Value: v} }

func TestAnchorIntoSecondRoot(t *testing.T) {
	app := repo(t, map[string]string{"S.kt": spacing})
	lib := repo(t, map[string]string{"Row.kt": "@Composable\nfun Row() {\n Column(verticalArrangement = Arrangement.spacedBy(Spacing.lg)) {}\n}\n"})
	rep, err := discover.Repo(app, lib)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(gapElement(filepath.ToSlash(filepath.Join(lib, "Row.kt"))+"#Row", nil), rep, app, lib)
	if err != nil {
		t.Fatal(err)
	}
	if got := keys(r.Findings); !reflect.DeepEqual(got, []key{{WrongToken, "1", "gap", discover.Android}}) {
		t.Fatalf("findings = %+v checks = %+v", r.Findings, r.Checks)
	}
}

func TestPlanLookupByRole(t *testing.T) {
	toks := []discover.Token{
		{Name: "warningContainer", Qualified: "RedesignMoneymanExtendedColors.warningContainer", Value: "#FFE5CFFF"},
		{Name: "onSurface", Qualified: "BrandColorScheme.moneyman.onSurface", Value: "#1E201EFF"},
		{Name: "onSurface", Qualified: "BrandColorScheme.goPrestamo.onSurface", Value: "#25202EFF"},
		{Name: "warning", Qualified: "BrandColorScheme.moneyman.warning", Value: "#FF8B2EFF"},
		{Name: "warning", Qualified: "BrandColorScheme.goPrestamo.warning", Value: "#FF8B2EFF"},
	}
	cases := []struct{ name, figma, want string }{
		{"RedesignExtendedColors.warningContainer", "#FFEDDEFF", "RedesignMoneymanExtendedColors.warningContainer"},
		{"theme.colors.onSurface", "#25202EFF", "BrandColorScheme.goPrestamo.onSurface"},
		{"theme.colors.onSurface", "#000000FF", ""},
		{"theme.extended.warning", "#000000FF", "BrandColorScheme.moneyman.warning"},
		{"theme.extended.nope", "#000000FF", ""},
		{"warningContainer", "#000000FF", "RedesignMoneymanExtendedColors.warningContainer"},
	}
	for _, c := range cases {
		got := ""
		if tk := planLookup(c.name, discover.Colour, c.figma, toks); tk != nil {
			got = tk.Qualified
		}
		if got != c.want {
			t.Errorf("planLookup(%s, %s) = %q, want %q", c.name, c.figma, got, c.want)
		}
	}
}

func TestNotBuiltElementIsSkipped(t *testing.T) {
	root := repo(t, map[string]string{
		"S.kt":   spacing,
		"Row.kt": "@Composable\nfun Row() {\n Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {}\n}\n",
	})
	els := gapElement("Row.kt#Row", map[discover.Platform]string{discover.Android: "Spacing.nope"})
	els[0].NotBuilt = "drawn by the shared library"
	r := run(t, root, els)
	if len(r.Findings) != 0 || r.States["1"] != NotChecked || r.Summary.NotChecked != 1 {
		t.Fatalf("findings=%+v states=%v summary=%+v", r.Findings, r.States, r.Summary)
	}
	for _, c := range r.Checks {
		if c.Reason != "not built: drawn by the shared library" {
			t.Fatalf("check = %+v", c)
		}
	}
}
