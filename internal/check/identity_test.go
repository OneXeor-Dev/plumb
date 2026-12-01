package check

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

const toolbar = "../../testdata/projects/toolbar"

func toolbarPlan(t *testing.T) []match.Element {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/plans/toolbar.plan.json")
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

func TestSeededIconDefectsFound(t *testing.T) {
	r := run(t, toolbar, toolbarPlan(t))
	want := []key{
		{WrongIcon, "2:11", "icon", discover.Android},
		{WrongIcon, "2:11", "icon", discover.IOS},
		{WrongIcon, "2:12", "icon", discover.Android},
	}
	if got := keys(r.Findings); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings:\n got %v\nwant %v", got, want)
	}
	if r.States["2:10"] != OK || r.States["2:20"] != OK {
		t.Fatalf("states = %v", r.States)
	}
}

func TestCleanIconsHaveNoFindings(t *testing.T) {
	root := t.TempDir()
	copyTree(t, toolbar, root)
	write(t, root, "android/ui/src/main/java/app/ui/Toolbar.kt", `@Composable
fun AppToolbar() { Row { BackAction(); CloseAction(); SearchAction(); PrimaryButton("Save") {} } }
@Composable
fun BackAction() { Icon(painterResource(R.drawable.arrow_back), null) }
@Composable
fun CloseAction() { Icon(painterResource(R.drawable.ic_close), null) }
@Composable
fun SearchAction() { Icon(Icons.Outlined.Search, null) }
`)
	write(t, root, "ios/App/UI/Toolbar.swift", `struct AppToolbar: View { var body: some View { HStack { BackAction(); PrimaryButton(title: "Save") } } }
struct BackAction: View { var body: some View { Image(.arrowBack) } }
struct CloseAction: View { var body: some View { Image(uiImage: UIImage(named: "Close")!) } }
struct SearchAction: View { var body: some View { Image(systemName: "magnifyingglass") } }
`)
	r := run(t, root, toolbarPlan(t))
	if len(r.Findings) != 0 {
		t.Fatalf("findings on clean code: %+v", r.Findings)
	}
	for _, id := range []string{"2:10", "2:11", "2:12", "2:20"} {
		if r.States[id] != OK {
			t.Errorf("%s = %s", id, r.States[id])
		}
	}
}

func iconElement(id, anchor, identity string, plan map[discover.Platform]string) match.Element {
	return match.Element{ID: id, Path: "Bar/" + id, Kind: figma.KindIcon, Anchors: map[discover.Platform]string{discover.Android: anchor},
		Props: []match.Prop{{Prop: figmaProp("icon", identity), Plan: plan}}}
}

const drawables = `<vector/>`

func iconRepo(t *testing.T, code string) string {
	return repo(t, map[string]string{
		"res/drawable/ic_close.xml":   drawables,
		"res/drawable/ic_star.xml":    drawables,
		"res/drawable/arrow_back.xml": drawables,
		"Bar.kt":                      code,
	})
}

func state(r *Result, id string) Check {
	for _, c := range r.Checks {
		if c.ElementID == id && c.Platform == discover.Android {
			return c
		}
	}
	return Check{}
}

func TestIconGuards(t *testing.T) {
	cases := []struct {
		name, code, reason string
		plan               map[discover.Platform]string
	}{
		{"platform icon against an asset", "fun Bar() { Icon(Icons.Filled.Close, null) }",
			"code uses Close, expected R.drawable.arrow_back: one is a platform icon, the other an asset", nil},
		{"several references", "fun Bar() { Icon(painterResource(R.drawable.ic_star), null); Icon(painterResource(R.drawable.ic_close), null) }",
			"ambiguous site: 2 icon references in the anchored code", nil},
		{"interpolated name", `fun Bar() { Icon(painterResource(id = res("ic_$name")), null) }`,
			"no icon referenced in the anchored code", nil},
	}
	for _, c := range cases {
		r := run(t, iconRepo(t, c.code), []match.Element{iconElement("1", "Bar.kt#Bar", "Icons/Arrow Back", c.plan)})
		if got := state(r, "1"); got.State != NotChecked || got.Reason != c.reason || len(r.Findings) != 0 {
			t.Errorf("%s: %+v findings=%+v", c.name, got, r.Findings)
		}
	}
}

func TestIconOfAnotherElementIsNotAFinding(t *testing.T) {
	root := iconRepo(t, "fun Bar() { Icon(painterResource(R.drawable.ic_star), null) }")
	els := []match.Element{
		iconElement("1", "Bar.kt#Bar", "Icons/Arrow Back", nil),
		iconElement("2", "Bar.kt#Bar", "Star", map[discover.Platform]string{discover.Android: "R.drawable.ic_star"}),
	}
	r := run(t, root, els)
	if got := state(r, "1"); got.State != NotChecked || got.Reason != "the only icon in the anchored code belongs to element 2" {
		t.Fatalf("%+v findings=%+v", got, r.Findings)
	}
	if state(r, "2").State != OK {
		t.Fatalf("element 2: %+v", state(r, "2"))
	}
}

func TestUnknownIdentityIsNotChecked(t *testing.T) {
	root := iconRepo(t, "fun Bar() { Icon(painterResource(R.drawable.ic_star), null) }")
	r := run(t, root, []match.Element{iconElement("1", "Bar.kt#Bar", "Icons/Close", nil)}) // ic_close is a candidate only
	if got := state(r, "1"); got.State != NotChecked || len(r.Findings) != 0 {
		t.Fatalf("%+v findings=%+v", got, r.Findings)
	}
}

func TestComponentNotCalledDirectlyIsNotAFinding(t *testing.T) {
	root := repo(t, map[string]string{
		"Button.kt": "@Composable\nfun PrimaryButton(text: String) {}\n",
		"Screen.kt": "@Composable\nfun Screen() { Actions() }\n@Composable\nfun Actions() { PrimaryButton(\"Save\") }\n",
	})
	el := match.Element{ID: "1", Path: "Submit", Kind: figma.KindComponent, Anchors: map[discover.Platform]string{discover.Android: "Screen.kt#Screen"},
		Props: []match.Prop{{Prop: figmaProp("component", "Buttons/Primary Button")}}}
	r := run(t, root, []match.Element{el})
	if got := state(r, "1"); got.State != NotChecked || got.Reason != "PrimaryButton is not called directly in the anchored code" || len(r.Findings) != 0 {
		t.Fatalf("%+v findings=%+v", got, r.Findings)
	}
}

func TestGeneratedAssetSymbol(t *testing.T) {
	assets := []discover.Token{{Name: "ArrowBack", Qualified: "ArrowBack"}, {Name: "Close", Qualified: "Close"}}
	refs := iconRefs(&Site{Toks: source.Lex(`Image(.arrowBack)`)}, discover.IOS, assets)
	if len(refs) != 1 || refs[0].name != "ArrowBack" || refs[0].platform {
		t.Fatalf("refs = %+v", refs)
	}
}
