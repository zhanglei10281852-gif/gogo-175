package frame

import (
	"math"
	"strings"
	"testing"
)

const smallTable = `# name: Pilot wave
# about: a handful of interviews
# missing: -, 99
# count: n
region   age    sex      n
north    18-34  female   3
north    35+    male     2
south    18-34  male     1
south    35+    female   4
east     -      female   2
`

const weightedTable = `# name: Weighted pilot
# weight: dw
region   brand    dw
north    alpha    1.5
north    beta     0.5
south    alpha    2.0
south    beta     1.0
`

func TestParseReadsHeadersAndRows(t *testing.T) {
	f, err := ParseString("pilot.dat", smallTable)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if f.Name != "Pilot wave" || f.About != "a handful of interviews" {
		t.Fatalf("name=%q about=%q", f.Name, f.About)
	}
	if f.Source != "pilot.dat" {
		t.Fatalf("source=%q", f.Source)
	}
	if f.Rows() != 12 {
		t.Fatalf("rows=%d, want 12", f.Rows())
	}
	if got := strings.Join(f.Variables(), ","); got != "region,age,sex" {
		t.Fatalf("variables=%q; the frequency column is not a variable", got)
	}
	if got := strings.Join(f.Levels("region"), ","); got != "north,south,east" {
		t.Fatalf("region levels=%q, want them in the order they were first met", got)
	}
	if got := strings.Join(f.Levels("age"), ","); got != "18-34,35+" {
		t.Fatalf("age levels=%q", got)
	}
	if !f.Has("sex") || f.Has("brand") {
		t.Fatalf("Has is wrong: sex=%v brand=%v", f.Has("sex"), f.Has("brand"))
	}
	if got, want := f.Counts("region"), []int{5, 5, 2}; !sameInts(got, want) {
		t.Fatalf("region counts=%v, want %v", got, want)
	}
	if got, want := f.Counts("age"), []int{4, 6}; !sameInts(got, want) {
		t.Fatalf("age counts=%v, want %v; the two missing codes do not belong to a level", got, want)
	}
	if f.Missing("age") != 2 || f.Missing("region") != 0 {
		t.Fatalf("missing: age=%d region=%d", f.Missing("age"), f.Missing("region"))
	}
	if f.Complete("region", "sex") != true || f.Complete("region", "age") != false {
		t.Fatalf("Complete is wrong")
	}
	if f.LevelIndex("region", "south") != 1 || f.LevelIndex("region", "west") != -1 {
		t.Fatalf("LevelIndex is wrong")
	}
	if f.LevelCount("sex") != 2 {
		t.Fatalf("sex has %d levels", f.LevelCount("sex"))
	}
	if f.Level("region", 0) != "north" || f.Level("age", 10) != "" {
		t.Fatalf("Level is wrong: %q %q", f.Level("region", 0), f.Level("age", 10))
	}
	if f.Code("age", 10) != -1 {
		t.Fatalf("the missing answer on row 10 reads as code %d", f.Code("age", 10))
	}
	if rows := f.RowsAt("region", 2); len(rows) != 2 || rows[0] != 10 || rows[1] != 11 {
		t.Fatalf("RowsAt(region,2)=%v", rows)
	}
	summary := f.Summary()
	for _, want := range []string{"Pilot wave", "12 respondents", "expanded from a n column",
		"weight of one", "-, 99 read as no answer", "north=5", "18-34=4"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("the summary says nothing about %q:\n%s", want, summary)
		}
	}
}

func TestDesignWeightsAreReadAndUsed(t *testing.T) {
	f, err := ParseString("weighted.dat", weightedTable)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if f.Rows() != 4 {
		t.Fatalf("rows=%d", f.Rows())
	}
	weights := f.DesignWeights()
	if !sameFloats(weights, []float64{1.5, 0.5, 2.0, 1.0}) {
		t.Fatalf("design weights=%v", weights)
	}
	weights[0] = 99
	if again := f.DesignWeights(); again[0] != 1.5 {
		t.Fatalf("writing into the design weights reached the frame: %v", again)
	}
	totals, err := f.Totals("region", f.DesignWeights())
	if err != nil {
		t.Fatalf("Totals: %v", err)
	}
	if !sameFloats(totals, []float64{2.0, 3.0}) {
		t.Fatalf("region totals=%v, want [2 3]", totals)
	}
	if _, err := f.Totals("region", []float64{1, 2}); err == nil {
		t.Fatalf("two weights for four respondents were accepted")
	}
	if _, err := f.Totals("colour", f.DesignWeights()); err == nil {
		t.Fatalf("a variable that is not there was accepted")
	}
	if !strings.Contains(f.Summary(), "weights taken from dw") {
		t.Fatalf("the summary does not say where the weights came from:\n%s", f.Summary())
	}
}

// TestLevelsAreTheCallersCopy covers the level lists a frame hands out. The order
// a variable's levels are in is the order the margins are lined up on and the
// order a crosstab comes out in, so a reader that sorts or filters what it was
// given must not be able to reach it.
func TestLevelsAreTheCallersCopy(t *testing.T) {
	f, err := ParseString("pilot.dat", smallTable)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	const want = "north,south,east"

	mine := f.Levels("region")
	mine[0] = "REWRITTEN"
	if got := strings.Join(f.Levels("region"), ","); got != want {
		t.Fatalf("writing into the levels changed the frame: %q", got)
	}

	one, two := f.Levels("region"), f.Levels("region")
	one[1] = "REWRITTEN"
	if two[1] == "REWRITTEN" {
		t.Fatalf("two readers share one slice")
	}

	// Sorting the levels for an index does not reorder the frame, which is what
	// the level numbers are tied to.
	sorted := f.SortedLevels("region")
	if got := strings.Join(sorted, ","); got != "east,north,south" {
		t.Fatalf("SortedLevels=%q", got)
	}
	if got := strings.Join(f.Levels("region"), ","); got != want {
		t.Fatalf("sorting an index reordered the frame: %q, want %q", got, want)
	}
	for i, level := range f.Levels("region") {
		if f.LevelIndex("region", level) != i {
			t.Fatalf("level %q is at %d but numbered %d", level, i, f.LevelIndex("region", level))
		}
	}
	if got, want := f.Counts("region"), []int{5, 5, 2}; !sameInts(got, want) {
		t.Fatalf("region counts=%v, want %v", got, want)
	}
}

func TestParseRefusesBrokenFiles(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"no heading", "# name: nothing\n", "no column heading"},
		{"no rows", "region age\n", "holds no respondents"},
		{"repeated column", "region region\nnorth south\n", "appears twice"},
		{"short row", "region age\nnorth\n", "1 fields for 2 columns"},
		{"missing count column", "# count: n\nregion age\nnorth 18-34\n", "count column n is not in the heading"},
		{"missing weight column", "# weight: dw\nregion age\nnorth 18-34\n", "weight column dw is not in the heading"},
		{"count not a number", "# count: n\nregion n\nnorth two\n", "not a whole number"},
		{"count negative", "# count: n\nregion n\nnorth -3\n", "cannot be negative"},
		{"weight not a number", "# weight: dw\nregion dw\nnorth heavy\n", "not a number"},
		{"weight not positive", "# weight: dw\nregion dw\nnorth 0\n", "must be positive"},
	}
	for _, c := range cases {
		_, err := ParseString("broken.dat", c.text)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestZeroFrequencyRowsAreDropped(t *testing.T) {
	f, err := ParseString("zero.dat", "# count: n\nregion n\nnorth 2\nsouth 0\neast 1\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if f.Rows() != 3 {
		t.Fatalf("rows=%d, want 3", f.Rows())
	}
	if got := strings.Join(f.Levels("region"), ","); got != "north,south,east" {
		t.Fatalf("levels=%q; a level met on a zero row is still a level", got)
	}
	if got, want := f.Counts("region"), []int{2, 0, 1}; !sameInts(got, want) {
		t.Fatalf("counts=%v, want %v", got, want)
	}
}

func sameInts(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func sameFloats(got, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if math.Abs(got[i]-want[i]) > 1e-12 {
			return false
		}
	}
	return true
}
