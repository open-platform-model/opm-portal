package ui

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what the portal takes from Loom's design system: that the
// copies are unchanged, that the portal adds no color of its own, that the
// theme can be read, and that a circle has the shapes of Loom's.

const (
	loomDir     = "static/vendor/loom"
	loomTestDir = "testdata/loom"

	noCommit = "CHECKSUMS names no commit of loom-design"
)

var (
	loomCommit = regexp.MustCompile(`(?m)^# commit ([0-9a-f]{40})$`)
	loomURL    = regexp.MustCompile(`url\(["']?([^"')]+)["']?\)`)
)

// copyProblems names each way in which the files of dir are not the copies
// that its CHECKSUMS lists: one that differs, one that is gone, one that
// nobody listed, and a list that names no commit.
func copyProblems(dir fs.FS) []string {
	list, err := fs.ReadFile(dir, "CHECKSUMS")
	if err != nil {
		return []string{"there is no list CHECKSUMS: " + err.Error()}
	}
	var out []string
	if !loomCommit.Match(list) {
		out = append(out, noCommit)
	}
	listed := map[string]bool{"CHECKSUMS": true}
	for sc := bufio.NewScanner(strings.NewReader(string(list))); sc.Scan(); {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sum, name, ok := strings.Cut(line, "  ")
		if !ok {
			out = append(out, fmt.Sprintf("the line %q is not '<sha256>  <file>'", line))
			continue
		}
		listed[name] = true
		b, err := fs.ReadFile(dir, name)
		if err != nil {
			out = append(out, name+" is listed and gone")
			continue
		}
		if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != sum {
			out = append(out, name+" differs from the copy that CHECKSUMS lists")
		}
	}
	err = fs.WalkDir(dir, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !listed[name] {
			out = append(out, name+" is not in CHECKSUMS")
		}
		return err
	})
	if err != nil {
		out = append(out, err.Error())
	}
	return out
}

// TestLoomsFilesAreUnchangedCopies: every file of Loom in the portal is the
// one of the named commit, the stylesheet and what it loads are there with
// their licenses, and the state.js that the tests read is of the same commit.
func TestLoomsFilesAreUnchangedCopies(t *testing.T) {
	commits := map[string]bool{}
	for _, dir := range []string{loomDir, loomTestDir} {
		for _, line := range copyProblems(os.DirFS(dir)) {
			t.Errorf("%s: %s", dir, line)
		}
		list, err := os.ReadFile(path.Join(dir, "CHECKSUMS"))
		if err != nil {
			t.Fatal(err)
		}
		if m := loomCommit.FindSubmatch(list); m != nil {
			commits[string(m[1])] = true
		}
	}
	if len(commits) != 1 {
		t.Errorf("the copies are of the commits %v, want one", slices.Collect(maps.Keys(commits)))
	}

	css, err := os.ReadFile(path.Join(loomDir, "loom.css"))
	if err != nil {
		t.Fatalf("the portal holds no copy of loom.css yet: %v", err)
	}
	loads := loomURL.FindAllStringSubmatch(string(css), -1)
	if len(loads) == 0 {
		t.Error("loom.css loads no letters, so this test reads the wrong file")
	}
	for _, m := range loads {
		if _, err := os.Stat(path.Join(loomDir, m[1])); err != nil {
			t.Errorf("loom.css loads %s, which is not beside it", m[1])
		}
	}
	licenses := 0
	err = fs.WalkDir(os.DirFS(loomDir), ".", func(name string, d fs.DirEntry, err error) error {
		if strings.HasPrefix(path.Base(name), "LICENSE") {
			licenses++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if licenses < 2 {
		t.Errorf("%d license files beside Loom's letters and icons, want one for each of the two", licenses)
	}
}

// TestACopyThatWasTouchedIsNamed: the check above fails, and names the file,
// when one byte changes, when a file is gone, and when one was added.
func TestACopyThatWasTouchedIsNamed(t *testing.T) {
	const css = "body{color:var(--ink)}"
	sum := sha256.Sum256([]byte(css))
	list := "# commit " + strings.Repeat("a1", 20) + "\n" + hex.EncodeToString(sum[:]) + "  loom.css\n"
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	for name, tc := range map[string]struct {
		dir  fstest.MapFS
		want string
	}{
		"unchanged":      {fstest.MapFS{"CHECKSUMS": file(list), "loom.css": file(css)}, ""},
		"one byte":       {fstest.MapFS{"CHECKSUMS": file(list), "loom.css": file(strings.Replace(css, "ink", "inc", 1))}, "loom.css differs"},
		"gone":           {fstest.MapFS{"CHECKSUMS": file(list)}, "loom.css is listed and gone"},
		"not listed":     {fstest.MapFS{"CHECKSUMS": file(list), "loom.css": file(css), "icons/x.svg": file("<svg/>")}, "icons/x.svg is not in CHECKSUMS"},
		"without commit": {fstest.MapFS{"CHECKSUMS": file(strings.SplitAfter(list, "\n")[1]), "loom.css": file(css)}, "names no commit"},
	} {
		t.Run(name, func(t *testing.T) {
			got := copyProblems(tc.dir)
			if tc.want == "" {
				if len(got) != 0 {
					t.Errorf("problems with an unchanged copy: %v", got)
				}
				return
			}
			mustName(t, name, got, tc.want)
		})
	}
}

// --- the portal's own stylesheet ---

var (
	cssString   = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	cssOwnValue = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|light-dark)\(`)
	cssWord     = regexp.MustCompile(`(?i)(?:^|[\s,(])(white|black|red|green|blue|gr[ae]y|silver|orange|yellow|gold|brown|pink|purple|navy|teal|maroon|olive|lime|aqua|cyan|magenta|fuchsia|beige|ivory|crimson|tomato|salmon|coral|khaki|indigo|violet|(?:light|dark|slate|dim)[a-z]+)(?:$|[\s,)])`)
	cssVar      = regexp.MustCompile(`var\(\s*(--[\w-]+)`)
	cssVarSet   = regexp.MustCompile(`(?:^|[{;\s])(--[\w-]+)\s*:`)
)

// ownColors names each color in own that is no variable of Loom's: a value
// that is written out, and a variable that neither stylesheet sets.
func ownColors(own, loom string) []string {
	var out []string
	own = cssComment.ReplaceAllString(own, "")
	known := map[string]bool{}
	for _, css := range []string{own, cssComment.ReplaceAllString(loom, "")} {
		for _, m := range cssVarSet.FindAllStringSubmatch(css, -1) {
			known[m[1]] = true
		}
	}
	for _, r := range cssRule.FindAllStringSubmatch(own, -1) {
		selector := strings.Join(strings.Fields(r[1]), " ")
		for _, d := range cssAnyDecl.FindAllStringSubmatch(r[2], -1) {
			prop, value := d[1], d[2]
			value = cssString.ReplaceAllString(value, "")
			for _, m := range cssVar.FindAllStringSubmatch(value, -1) {
				if !known[m[1]] {
					out = append(out, fmt.Sprintf("%s { %s } reads %s, which nobody sets", selector, prop, m[1]))
				}
			}
			bare := cssURL.ReplaceAllString(cssVarCall.ReplaceAllString(value, ""), "")
			if m := cssOwnValue.FindString(bare); m != "" {
				out = append(out, fmt.Sprintf("%s { %s } has the color %s of its own", selector, prop, m))
			}
			if m := cssWord.FindStringSubmatch(bare); m != nil && !strings.HasPrefix(prop, "grid") && !strings.HasPrefix(prop, "animation") {
				out = append(out, fmt.Sprintf("%s { %s } has the color %s of its own", selector, prop, m[1]))
			}
		}
	}
	slices.Sort(out)
	return out
}

var (
	// cssAnyDecl also reads a variable with a digit in its name.
	cssAnyDecl = regexp.MustCompile(`([\w-]+)\s*:\s*([^;]+)`)
	cssURL     = regexp.MustCompile(`url\([^)]*\)`)
	cssVarCall = regexp.MustCompile(`var\(\s*--[\w-]+\s*\)`)
)

// TestThePortalAddsNoColorOfItsOwn: portal.css names colors only by the
// variables of loom.css, and it gives each circle its colors, because the
// circles of the server carry none.
func TestThePortalAddsNoColorOfItsOwn(t *testing.T) {
	own, err := os.ReadFile("static/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	loom, err := os.ReadFile(path.Join(loomDir, "loom.css"))
	if err != nil {
		t.Errorf("the portal holds no copy of loom.css yet: %v", err)
	}
	for _, line := range ownColors(string(own), string(loom)) {
		t.Errorf("portal.css: %s", line)
	}
	for state := range circleStates {
		if !regexp.MustCompile(`\[data-state=["']?` + state + `["']?\]`).Match(own) {
			t.Errorf("portal.css gives the circle %q no color", state)
		}
	}
}

// TestAColorOfItsOwnIsNamed: the check above can fail.
func TestAColorOfItsOwnIsNamed(t *testing.T) {
	const loom = ":root{--ink:#111;--error:light-dark(#a00,#e88)}"
	for css, want := range map[string]string{
		"a{color:#ab2a22}":                                 "#ab2a22",
		"a{background:rgb(1 2 3)}":                         "rgb(",
		"a{border:1px solid red}":                          "red",
		"a{color:light-dark(var(--ink),#fff)}":             "light-dark(",
		"a{color:var(--brass)}":                            "--brass",
		"@media (max-width:820px){a{fill:var(--error-x)}}": "--error-x",
	} {
		mustName(t, css, ownColors(css, loom), want)
	}
	for _, css := range []string{
		"a{color:var(--ink);border:1px solid transparent;fill:currentColor;white-space:nowrap}",
		"a{color:color-mix(in srgb,var(--error) 86%,var(--ink))}",
		"a{--mine:var(--ink);color:var(--mine)}",
		`a::before{content:"red #fff"}`,
		"@media (forced-colors:active){a{border-color:CanvasText}}",
	} {
		if got := ownColors(css, loom); len(got) != 0 {
			t.Errorf("%s is flagged: %v", css, got)
		}
	}
}

// --- the theme ---

// graphite reads the values of the theme Graphite, with what every theme
// shares, in light and in dark.
func graphite(t *testing.T) map[string]map[string][3]float64 {
	t.Helper()
	css, err := os.ReadFile(path.Join(loomDir, "loom.css"))
	if err != nil {
		t.Fatalf("the portal holds no copy of loom.css yet: %v", err)
	}
	out := map[string]map[string][3]float64{"light": {}, "dark": {}}
	hexes := regexp.MustCompile(`^(?:light-dark\((#[0-9a-f]{3,6}),\s*(#[0-9a-f]{3,6})\)|(#[0-9a-f]{3,6}))$`)
	found := false
	for _, r := range cssRule.FindAllStringSubmatch(cssComment.ReplaceAllString(string(css), ""), -1) {
		sel := selectorList(r[1])
		theme := slices.Contains(sel, "[data-theme=graphite]")
		if !theme && !slices.Contains(sel, ":root") {
			continue
		}
		found = found || theme
		for _, d := range cssAnyDecl.FindAllStringSubmatch(r[2], -1) {
			name, value := d[1], strings.TrimSpace(d[2])
			m := hexes.FindStringSubmatch(strings.ToLower(value))
			if !strings.HasPrefix(name, "--") || m == nil {
				continue
			}
			if _, set := out["light"][name]; set && !theme {
				continue
			}
			light, dark := m[1], m[2]
			if m[3] != "" {
				light, dark = m[3], m[3]
			}
			out["light"][name], out["dark"][name] = rgbOf(t, light), rgbOf(t, dark)
		}
	}
	if !found {
		t.Fatal("loom.css holds no theme Graphite")
	}
	return out
}

// TestNoPageAnimatesIn: the line of a slow request is the only thing that the
// portal's own stylesheet animates.
func TestNoPageAnimatesIn(t *testing.T) {
	own, err := os.ReadFile("static/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	css := cssComment.ReplaceAllString(string(own), "")
	for _, r := range cssRule.FindAllStringSubmatch(css, -1) {
		if strings.Contains(r[2], "animation") && strings.TrimSpace(r[1]) != "body.is-loading::before" {
			t.Errorf("%s is animated", strings.TrimSpace(r[1]))
		}
	}
	if got := strings.Count(css, "@keyframes"); got != 1 {
		t.Errorf("portal.css holds %d animations, want the one of the line", got)
	}
}

func rgbOf(t *testing.T, hexText string) [3]float64 {
	t.Helper()
	h := strings.TrimPrefix(hexText, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil || len(h) != 6 {
		t.Fatalf("%q is no color", hexText)
	}
	return [3]float64{float64(n >> 16), float64(n >> 8 & 0xff), float64(n & 0xff)}
}

// TestGraphiteCanBeRead: each color of a text has 4.5 to 1 on the grounds
// that a page of the portal puts it on, and each ring and each line that a
// field can have 3 to 1, in light and in dark. Whether a page uses them that
// way is measured in a browser (test/browser/installed.py).
func TestGraphiteCanBeRead(t *testing.T) {
	theme := graphite(t)
	pairs := []struct {
		names, grounds string
		min            float64
	}{
		{"--ink --ink-2 --muted --error", "--ground --surface --list --strip", textFloor},
		{"--act-text", "--ground --surface --act-tint", textFloor},
		{"--error", "--error-tint", textFloor},
		{"--nav --nav-on", "--side", textFloor},
		{"--nav-on", "--nav-ground", textFloor},
		{"--quiet-line --done --error --act --muted --ink-2", "--ground --surface", boundaryFloor},
	}
	for _, p := range pairs {
		for _, mode := range []string{"light", "dark"} {
			for _, name := range strings.Fields(p.names) {
				for _, ground := range strings.Fields(p.grounds) {
					fg, ok := theme[mode][name]
					bg, ok2 := theme[mode][ground]
					if !ok || !ok2 {
						t.Errorf("%s: loom.css sets no plain color for %s or %s", mode, name, ground)
						continue
					}
					if got := contrastRatio(fg, bg); got < p.min {
						t.Errorf("%s: %s on %s is %.2f to 1, below %.1f", mode, name, ground, got, p.min)
					}
				}
			}
		}
	}
}

// --- the circles ---

// circleStates are the states of Loom that the portal draws.
var circleStates = map[string]bool{"done": true, "work": true, "stopped": true, "error": true, "unknown": true, "planned": true}

// loomCircle is one state of state.js: its name in words and its numbers.
type loomCircle struct {
	says string
	at   []float64
}

// loomCircles reads the states out of Loom's own script.
func loomCircles(t *testing.T) map[string]loomCircle {
	t.Helper()
	js, err := os.ReadFile(path.Join(loomTestDir, "state.js"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]loomCircle{}
	for _, m := range regexp.MustCompile(`(?m)^\s*(\w+): \{ says: '([^']*)', at: \[([^\]]*)\]`).FindAllStringSubmatch(string(js), -1) {
		c := loomCircle{says: m[2]}
		for n := range strings.SplitSeq(m[3], ",") {
			f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
			if err != nil {
				t.Fatal(err)
			}
			c.at = append(c.at, f)
		}
		out[m[1]] = c
	}
	for state := range circleStates {
		if len(out[state].at) < 19 {
			t.Fatalf("state.js: the state %q cannot be read", state)
		}
	}
	return out
}

var aNumber = regexp.MustCompile(`-?\d*\.?\d+`)

// numbersOf are the numbers in the attribute key of n, in order.
func numbersOf(n *html.Node, key string) []float64 {
	found := aNumber.FindAllString(attr(n, key), -1)
	out := make([]float64, 0, len(found))
	for _, s := range found {
		f, _ := strconv.ParseFloat(s, 64)
		out = append(out, f)
	}
	return out
}

func sameNumbers(got, want []float64) bool {
	return slices.EqualFunc(got, want, func(a, b float64) bool { return math.Abs(a-b) < 0.01 })
}

// checkCircle holds one drawn circle against the state of the same name in
// Loom's script: the ring with its gaps, the line of seven points and the
// dot. What is not seen (a line without a width, a dot without a size) may be
// left out.
func checkCircle(t *testing.T, svg *html.Node, loom map[string]loomCircle) {
	t.Helper()
	state := attr(svg, "data-state")
	its, ok := loom[state]
	if !ok {
		t.Errorf("a circle has the state %q, which Loom does not know", state)
		return
	}
	if attr(svg, "viewBox") != "0 0 24 24" && attr(svg, "viewbox") != "0 0 24 24" {
		t.Errorf("%s: the view box is not Loom's", state)
	}
	circles := descendants(svg, func(n *html.Node) bool { return n.Data == "circle" })
	lines := descendants(svg, func(n *html.Node) bool { return n.Data == "path" })
	if len(circles) == 0 {
		t.Errorf("%s: the circle has no ring", state)
		return
	}
	checkRing(t, state, circles[0], its)
	checkSign(t, state, circles[1:], lines, its)
	for _, n := range append(circles, lines...) {
		for _, key := range []string{"fill", "stroke"} {
			if v := attr(n, key); v != "" && v != "none" {
				t.Errorf("%s: a part of the circle carries the color %s=%q; portal.css gives it", state, key, v)
			}
		}
	}
}

// checkRing holds the ring: its place, its width and its gaps.
func checkRing(t *testing.T, state string, ring *html.Node, its loomCircle) {
	t.Helper()
	for key, want := range map[string][]float64{"cx": {12}, "cy": {12}, "r": {10}, "stroke-width": {its.at[18]}} {
		if got := numbersOf(ring, key); !sameNumbers(got, want) {
			t.Errorf("%s: the ring has %s %v, want %v", state, key, got, want)
		}
	}
	var gaps []float64
	if len(its.at) > 19 && its.at[19] > 0 {
		gaps = []float64{2*math.Pi - its.at[19], its.at[19]}
	}
	if got := numbersOf(ring, "stroke-dasharray"); !sameNumbers(got, gaps) {
		t.Errorf("%s: the ring has the gaps %v, want %v", state, got, gaps)
	}
}

// checkSign holds the line and the dot on the circle. What Loom does not show,
// nobody shows.
func checkSign(t *testing.T, state string, dots, lines []*html.Node, its loomCircle) {
	t.Helper()
	if its.at[14] > 0 {
		if len(lines) != 1 || !sameNumbers(numbersOf(lines[0], "d"), its.at[:14]) || !sameNumbers(numbersOf(lines[0], "stroke-width"), its.at[14:15]) {
			t.Errorf("%s: the sign on the circle is not Loom's %v", state, its.at[:15])
		}
	}
	if its.at[17] > 0 {
		if len(dots) != 1 || !sameNumbers(slices.Concat(numbersOf(dots[0], "cx"), numbersOf(dots[0], "cy"), numbersOf(dots[0], "r")), its.at[15:18]) {
			t.Errorf("%s: the dot is not Loom's %v", state, its.at[15:18])
		}
	}
	for _, c := range dots {
		if r := numbersOf(c, "r"); its.at[17] == 0 && !sameNumbers(r, []float64{0}) {
			t.Errorf("%s: the circle has a dot, and Loom's has none", state)
		}
	}
	for _, l := range lines {
		if w := numbersOf(l, "stroke-width"); its.at[14] == 0 && !sameNumbers(w, []float64{0}) {
			t.Errorf("%s: the circle has a sign, and Loom's has none", state)
		}
	}
}

// TestCirclesHaveTheShapesOfLoom: each circle that the portal draws has the
// shapes of the state of the same name in Loom's state.js: the five of an app
// on Installed, and the one of a catalog that is not in use on Catalogs.
func TestCirclesHaveTheShapesOfLoom(t *testing.T) {
	loom := loomCircles(t)
	s := installedOf(t, apitest.AllowAll,
		app("a", "done", "Applied", "Healthy"), app("a", "work", "Reconciling", "Progressing"),
		app("a", "stopped", "Suspended", "Healthy"), app("a", "error", "Failed", "Degraded"),
		app("a", "unknown", "Unknown", "Unknown"))
	drawn := map[string]bool{}
	for _, body := range []string{s.get(t, "/installed").body, newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/catalogs").body} {
		for _, svg := range descendants(parsed(t, body), isCircle) {
			drawn[attr(svg, "data-state")] = true
			checkCircle(t, svg, loom)
		}
	}
	for state := range circleStates {
		if !drawn[state] {
			t.Errorf("no circle of the state %q on the lists that have one", state)
		}
	}
}

// --- reading a stylesheet ---

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRule    = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
)

// --- contrast ---

// The least contrast of WCAG 2.2 AA: of text, and of the edge of a control.
const (
	textFloor     = 4.5
	boundaryFloor = 3.0
)

// luminance is the WCAG 2 relative luminance of an sRGB color.
func luminance(rgb [3]float64) float64 {
	var lin [3]float64
	for i, c := range rgb {
		c /= 255
		if c <= 0.04045 {
			lin[i] = c / 12.92
		} else {
			lin[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// contrastRatio is the WCAG 2 contrast ratio of two colors, not rounded.
func contrastRatio(a, b [3]float64) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestContrastRatio checks the formula on two known pairs, so a wrong
// formula cannot pass every pair.
func TestContrastRatio(t *testing.T) {
	if got := contrastRatio([3]float64{0, 0, 0}, [3]float64{255, 255, 255}); math.Abs(got-21) > 1e-9 {
		t.Errorf("black on white = %v, want 21", got)
	}
	// Two colors between the ends: 4.165 by the WCAG formula.
	muted, bg := [3]float64{0x6a, 0x6f, 0x7a}, [3]float64{0xef, 0xe9, 0xdc}
	if got := contrastRatio(muted, bg); math.Abs(got-4.165) > 0.001 {
		t.Errorf("#6a6f7a on #efe9dc = %.4f, want 4.165", got)
	}
}

// selectorList splits a rule's selector into its comma-separated parts.
func selectorList(selector string) []string {
	parts := strings.Split(selector, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// mustName fails unless problems holds a line that names the defect want:
// a case of "the check can fail" proves the one check it is about, not that
// the sample CSS lacks many rules.
func mustName(t *testing.T, name string, problems []string, want string) {
	t.Helper()
	for _, p := range problems {
		if strings.Contains(p, want) {
			return
		}
	}
	t.Errorf("the check did not name %s (%q): %v", name, want, problems)
}
