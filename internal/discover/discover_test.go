package discover

import (
	"os"
	"path/filepath"
	"testing"
)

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

func find(r *Report, p Platform, qualified, mode string) (Token, bool) {
	for _, t := range r.Tokens {
		if t.Platform == p && t.Qualified == qualified && t.Mode == mode {
			return t, true
		}
	}
	return Token{}, false
}

func TestWalkSkipsBuildOutputOutsideGit(t *testing.T) {
	root := t.TempDir() // not a git checkout: the filtered walk is used
	write(t, root, "app/Spacing.kt", "object Spacing { val md = 12.dp }")
	write(t, root, "app/build/generated/Spacing.kt", "object Spacing { val md = 99.dp }")
	r, err := Repo(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Tokens) != 1 || r.Tokens[0].Value != "12" {
		t.Fatalf("tokens = %+v", r.Tokens)
	}
}

func TestAliasChainResolves(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Spacing.kt", "object Spacing {\n val md = 12.dp\n val edge = md\n val outer = edge\n}")
	r, _ := Repo(root)
	if tk, ok := find(r, Android, "Spacing.outer", ""); !ok || tk.Value != "12" || tk.Category != Spacing {
		t.Fatalf("outer = %+v ok=%v", tk, ok)
	}
}

func TestUnknownAliasReportedOnlyInTokenFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Spacing.kt", "object Spacing {\n val md = 12.dp\n val edge = missing\n}")
	write(t, root, "Other.kt", "object Config {\n val retries = maxRetries\n}")
	r, _ := Repo(root)
	if len(r.Unresolved) != 1 || r.Unresolved[0].Name != "edge" {
		t.Fatalf("unresolved = %+v", r.Unresolved)
	}
}

func TestAliasFollowsMode(t *testing.T) {
	root := t.TempDir()
	write(t, root, "res/values/colors.xml", `<resources><color name="brand">#FF000001</color><color name="accent">@color/brand</color></resources>`)
	write(t, root, "res/values-night/colors.xml", `<resources><color name="brand">#FF000002</color><color name="accent">@color/brand</color></resources>`)
	r, _ := Repo(root)
	light, _ := find(r, Android, "R.color.accent", "")
	dark, _ := find(r, Android, "R.color.accent", "dark")
	if light.Value != "#000001FF" || dark.Value != "#000002FF" {
		t.Fatalf("light=%+v dark=%+v", light, dark)
	}
}

func TestLocalsAndCommentsIgnored(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Screen.kt", "// val a = 1.dp\n@Composable\nfun Screen() {\n val local = 5.dp\n}\n")
	write(t, root, "Screen.swift", "struct S: View {\n  let pad: CGFloat = 9\n  var body: some View { Text(\"\") }\n}\n")
	r, _ := Repo(root)
	if len(r.Tokens) != 0 {
		t.Fatalf("tokens = %+v", r.Tokens)
	}
}

func TestLengthCategory(t *testing.T) {
	cases := []struct {
		name   string
		scopes []string
		file   string
		want   Category
	}{
		{"cardCornerRadius", nil, "X.kt", Radius},
		{"md", []string{"Spacing"}, "X.kt", Spacing},
		{"md", nil, "Dimens.kt", Spacing},
		{"icon", []string{"Sizes"}, "Sizes.kt", Dimension},
		{"small", []string{"AppShapes"}, "Theme.kt", Radius},
	}
	for _, c := range cases {
		if got := lengthCategory(c.name, c.scopes, c.file); got != c.want {
			t.Errorf("lengthCategory(%q, %v, %q) = %s, want %s", c.name, c.scopes, c.file, got, c.want)
		}
	}
}

func TestColorsetComponents(t *testing.T) {
	for in, want := range map[string]float64{"0xFF": 1, "255": 1, "0.5": 0.5, "1.000": 1, "0": 0} {
		if got, ok := component(in); !ok || got != want {
			t.Errorf("component(%q) = %v %v", in, got, ok)
		}
	}
	if _, ok := component(""); ok {
		t.Error("empty component must fail")
	}
}

func TestSwiftRGBRejectsByteScale(t *testing.T) {
	root := t.TempDir()
	write(t, root, "C.swift", "extension Color {\n static let a = Color(red: 255, green: 0, blue: 0)\n}\n")
	r, _ := Repo(root)
	if len(r.Tokens) != 0 || len(r.Unresolved) != 1 {
		t.Fatalf("tokens=%+v unresolved=%+v", r.Tokens, r.Unresolved)
	}
}

func TestThemeFactoryFunction(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Type.kt", `@Composable
internal fun AppTypography(): Typography {
    val family = AppFontFamily()
    return Typography(
        titleSmall = TextStyle(fontSize = 16.sp, lineHeight = 24.sp, fontFamily = family, fontWeight = FontWeight.Medium),
    )
}
fun AppColors() = lightColorScheme(primary = Color(0xFF000001))
`)
	r, _ := Repo(root)
	ts, ok1 := find(r, Android, "AppTypography.titleSmall", "")
	pc, ok2 := find(r, Android, "AppColors.primary", "")
	if !ok1 || ts.Value != "16/24/500" || !ok2 || pc.Value != "#000001FF" {
		t.Fatalf("tokens = %+v", r.Tokens)
	}
}

func TestPrivateAndTestSourcesIgnored(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ui/Screen.kt", "private val CardPadding = 16.dp\nobject Spacing { val md = 12.dp }\n")
	write(t, root, "ui/src/test/kotlin/Fixtures.kt", "object Spacing { val md = 99.dp }\n")
	write(t, root, "App/Theme.swift", "enum Spacing {\n  private static let hidden: CGFloat = 3\n  static let md: CGFloat = 12\n}\n")
	write(t, root, "AppTests/Theme.swift", "enum Spacing {\n  static let md: CGFloat = 77\n}\n")
	r, _ := Repo(root)
	if len(r.Tokens) != 2 {
		t.Fatalf("tokens = %+v", r.Tokens)
	}
	for _, tk := range r.Tokens {
		if tk.Value != "12" {
			t.Fatalf("unexpected token %+v", tk)
		}
	}
}

func TestCommonMainTokensCountForIOSWhenSwiftUsesThem(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ds/src/commonMain/kotlin/Spacing.kt", "object AppSpacing { val md = 12.dp }\nval Hairline = 1.dp\n")
	write(t, root, "ds/src/commonMain/kotlin/Radius.kt", "object AppRadius { val sm = 4.dp }\n")
	write(t, root, "ds/src/androidMain/kotlin/Extra.kt", "object AndroidOnly { val x = 2.dp }\n")
	write(t, root, "ios/App/Card.swift", "struct Card: View {\n  var body: some View { Text(\"\").padding(AppSpacing.shared.md).border(width: SpacingKt.Hairline) }\n}\n")
	r, _ := Repo(root)
	if _, ok := find(r, IOS, "AppSpacing.md", ""); !ok {
		t.Error("commonMain object used from Swift must be an iOS token")
	}
	if _, ok := find(r, IOS, "Hairline", ""); !ok {
		t.Error("top-level commonMain val used via <File>Kt must be an iOS token")
	}
	if _, ok := find(r, IOS, "AppRadius.sm", ""); ok {
		t.Error("commonMain object not referenced from Swift must stay Android only")
	}
	if _, ok := find(r, IOS, "AndroidOnly.x", ""); ok {
		t.Error("androidMain token must stay Android only")
	}
	if _, ok := find(r, Android, "AppSpacing.md", ""); !ok {
		t.Error("commonMain token must still count for Android")
	}
}
