package margin

import (
	"math"
	"strings"
	"testing"

	"rimweight/internal/frame"
)

const sample = `# count: n
region   sex      n
north    female   30
north    male     20
south    female   25
south    male     25
`

const targets = `# name: Frame estimates
# about: what the population looks like
region north 0.6
region south 0.4
sex female 0.51
sex male 0.49
`

func data(t *testing.T) *frame.Frame {
	t.Helper()
	f, err := frame.ParseString("sample.dat", sample)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func TestParseReadsMargins(t *testing.T) {
	set, err := ParseString("targets.margins", targets)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if set.Name != "Frame estimates" || set.About != "what the population looks like" {
		t.Fatalf("name=%q about=%q", set.Name, set.About)
	}
	if got := strings.Join(set.Variables(), ","); got != "region,sex" {
		t.Fatalf("variables=%q, want them in the order they were read", got)
	}
	if set.Count() != 2 {
		t.Fatalf("count=%d", set.Count())
	}
	if !set.Has("region") || set.Has("brand") {
		t.Fatalf("Has is wrong")
	}
	if set.Of("brand") != nil {
		t.Fatalf("a variable with no margin should come back as nothing")
	}
	region := set.Of("region")
	if got := strings.Join(region.Levels(), ","); got != "north,south" {
		t.Fatalf("region levels=%q", got)
	}
	if share, ok := region.Share("north"); !ok || math.Abs(share-0.6) > 1e-12 {
		t.Fatalf("north share=%g ok=%v", share, ok)
	}
	if _, ok := region.Share("west"); ok {
		t.Fatalf("a level with no share was reported as having one")
	}
	if math.Abs(region.Sum()-1) > 1e-12 {
		t.Fatalf("region shares add up to %g", region.Sum())
	}
	mine := region.Levels()
	mine[0] = "REWRITTEN"
	if again := set.Of("region").Levels(); again[0] != "north" {
		t.Fatalf("writing into the levels reached the margin: %v", again)
	}
	if got := strings.Join(set.SortedVariables(), ","); got != "region,sex" {
		t.Fatalf("sorted variables=%q", got)
	}
	if got := strings.Join(set.Variables(), ","); got != "region,sex" {
		t.Fatalf("sorting reordered the set: %q", got)
	}
	rendered := set.Render()
	for _, want := range []string{"Frame estimates", "what the population looks like",
		"region", "north", "60.00", "total", "100.00"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the rendering says nothing about %q:\n%s", want, rendered)
		}
	}
}

func TestValidateAcceptsMarginsThatFitTheData(t *testing.T) {
	set, err := ParseString("targets.margins", targets)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := set.Validate(data(t)); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// TestValidateRefusesMarginsThatCannotBeUsed covers every way a set of margins
// can be wrong in a way that would leave a weighting run quietly meaningless.
func TestValidateRefusesMarginsThatCannotBeUsed(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{
			"a variable the data does not have",
			"brand alpha 0.5\nbrand beta 0.5\n",
			"is not a variable",
		},
		{
			"a level the data does not have",
			"region north 0.4\nregion south 0.3\nregion west 0.3\n",
			"has no level",
		},
		{
			"a level the data has but the margin misses",
			"region north 1.0\n",
			"does not cover the level",
		},
		{
			"a share that is not positive",
			"region north 1.0\nregion south 0.0\n",
			"must be positive",
		},
		{
			"a negative share",
			"region north 1.2\nregion south -0.2\n",
			"must be positive",
		},
		{
			"a share that is not a number",
			"region north 0.6\nregion south NaN\n",
			"which is not a share",
		},
		{
			"an infinite share",
			"region north 0.6\nregion south Inf\n",
			"which is not a share",
		},
		{
			"shares that do not cover the population",
			"region north 0.5\nregion south 0.4\n",
			"add up to 0.900000, not 1",
		},
		{
			"shares that cover more than the population",
			"region north 0.7\nregion south 0.4\n",
			"add up to 1.100000, not 1",
		},
	}
	for _, c := range cases {
		set, err := ParseString("targets.margins", c.text)
		if err != nil {
			t.Fatalf("%s: Parse: %v", c.name, err)
		}
		err = set.Validate(data(t))
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestValidateRefusesAVariableWithMissingAnswers(t *testing.T) {
	f, err := frame.ParseString("gappy.dat",
		"# missing: -\n# count: n\nregion n\nnorth 30\n- 20\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	set, err := ParseString("targets.margins", "region north 1.0\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := set.Validate(f); err == nil ||
		!strings.Contains(err.Error(), "20 respondents have no answer") {
		t.Fatalf("Validate gave %v", err)
	}
}

func TestSharesJustInsideTheToleranceAreAccepted(t *testing.T) {
	set, err := ParseString("targets.margins", "region north 0.6\nregion south 0.4000004\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := set.Validate(data(t)); err != nil {
		t.Fatalf("shares within the tolerance were refused: %v", err)
	}
	set, err = ParseString("targets.margins", "region north 0.6\nregion south 0.4004\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := set.Validate(data(t)); err == nil {
		t.Fatalf("shares four ten-thousandths out were accepted")
	}
}

func TestParseRefusesBrokenMarginFiles(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"empty", "# name: nothing\n", "holds no margins"},
		{"too few fields", "region north\n", "needs 3 fields"},
		{"too many fields", "region north 0.5 extra\n", "needs 3 fields"},
		{"share not a number", "region north half\n", "not a number"},
		{"level twice", "region north 0.5\nregion north 0.5\n", "already has a share on line 1"},
	}
	for _, c := range cases {
		_, err := ParseString("targets.margins", c.text)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestValidateRefusesAnEmptySet(t *testing.T) {
	set := &Set{Source: "nothing", targets: map[string]*Target{}}
	if err := set.Validate(data(t)); err == nil ||
		!strings.Contains(err.Error(), "no margins were read") {
		t.Fatalf("an empty set gave %v", err)
	}
}
