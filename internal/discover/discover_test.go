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
	for _, tk := range r.Tokens {
		if tk.Category != Component {
			t.Fatalf("token from a local or a comment: %+v", tk)
		}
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

func TestComponentInventory(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ui/Button.kt", `@Composable
fun PrimaryButton(text: String, onClick: () -> Unit) { Text(text) }

@Composable
internal fun RowScope.ToolbarAction(icon: Int) {}

@Composable
private fun Hidden() {}

@Preview(name = "x")
@Composable
fun PrimaryButtonPreview() { PrimaryButton("a") {} }

@Composable
fun rememberThing(): Int = 1

fun NotComposable() {}
`)
	write(t, root, "ios/Button.swift", `struct PrimaryButton: View {
  var body: some View { Text("") }
}
private struct Hidden: View { var body: some View { Text("") } }
struct PrimaryButton_Previews: PreviewProvider { static var previews: some View { PrimaryButton() } }
struct Model: Codable {}
`)
	r, _ := Repo(root)
	var got []string
	for _, tk := range r.Tokens {
		if tk.Category == Component {
			got = append(got, string(tk.Platform)+" "+tk.Name)
		}
	}
	want := []string{"android PrimaryButton", "android ToolbarAction", "ios PrimaryButton"}
	if len(got) != len(want) {
		t.Fatalf("components = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("components = %v, want %v", got, want)
		}
	}
}

func TestIconInventory(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/src/main/res/drawable/ic_close.xml", `<?xml version="1.0"?><vector android:width="24dp"/>`)
	write(t, root, "app/src/main/res/drawable-hdpi/photo.png", "x")
	write(t, root, "app/src/main/res/drawable/bg_card.xml", `<shape/>`)
	write(t, root, "app/src/main/res/mipmap-hdpi/ic_launcher.png", "x")
	write(t, root, "shared/src/commonMain/composeResources/drawable/arrow_back.xml", `<vector/>`)
	write(t, root, "ios/App/Assets.xcassets/Close.imageset/Contents.json", `{}`)
	write(t, root, "ios/App/Assets.xcassets/custom.star.symbolset/Contents.json", `{}`)
	r, _ := Repo(root)
	got := map[string]bool{}
	for _, tk := range r.Tokens {
		if tk.Category == Icon {
			got[string(tk.Platform)+" "+tk.Qualified] = true
		}
	}
	for _, w := range []string{"android R.drawable.ic_close", "android R.drawable.photo", "android Res.drawable.arrow_back", "ios Close", "ios custom.star"} {
		if !got[w] {
			t.Errorf("missing %s in %v", w, got)
		}
	}
	if len(got) != 5 {
		t.Errorf("icons = %v (shape drawable and launcher icon must be excluded)", got)
	}
}

func TestSeveralRoots(t *testing.T) {
	app, lib := t.TempDir(), t.TempDir()
	write(t, app, "theme/Type.kt", "val AppTypography = Typography(titleSmall = TextStyle(fontSize = 16.sp))\n")
	write(t, lib, "ui/Button.kt", "@Composable\nfun PrimaryButton() {}\n")
	r, err := Repo(app, lib)
	if err != nil {
		t.Fatal(err)
	}
	if tk, ok := find(r, Android, "AppTypography.titleSmall", ""); !ok || tk.File != "theme/Type.kt" {
		t.Fatalf("app token: %+v %v", tk, ok)
	}
	if tk, ok := find(r, Android, "PrimaryButton", ""); !ok || tk.File != filepath.ToSlash(filepath.Join(lib, "ui/Button.kt")) {
		t.Fatalf("library token must carry its root: %+v %v", tk, ok)
	}
}

func TestSwiftHexPalette(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Palette.swift", `struct BrandColorScheme {
    let primary: UInt32
    static let moneyman = BrandColorScheme(
        primary: 0xFF8F_DB15,
        warningContainer: 0xFFFF_E5CF,
        mask: 0xFF,
        nested: Other(onSurface: 0xFF00_0000),
        shifted: 0xFF00_0000 >> 8
    )
}
`)
	r, _ := Repo(root)
	p, ok1 := find(r, IOS, "BrandColorScheme.moneyman.primary", "")
	w, ok2 := find(r, IOS, "BrandColorScheme.moneyman.warningContainer", "")
	if !ok1 || p.Value != "#8FDB15FF" || !ok2 || w.Value != "#FFE5CFFF" {
		t.Fatalf("tokens = %+v", r.Tokens)
	}
	for _, q := range []string{"mask", "nested", "onSurface", "shifted"} {
		if _, ok := find(r, IOS, "BrandColorScheme.moneyman."+q, ""); ok {
			t.Errorf("%s must not be a colour token", q)
		}
	}
}
