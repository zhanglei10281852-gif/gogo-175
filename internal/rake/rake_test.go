package rake

import (
	"math"
	"strings"
	"testing"

	"rimweight/internal/dataset"
	"rimweight/internal/frame"
	"rimweight/internal/margin"
)

func TestRakeHitsItsMargins(t *testing.T) {
	f, set, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := set.Validate(f); err != nil {
		t.Fatalf("validate: %v", err)
	}
	result, err := Run(f, set)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Converged {
		t.Fatalf("the run did not settle: %+v", result.History)
	}
	if result.Passes < 1 || result.Passes > 10 {
		t.Fatalf("the run took %d passes", result.Passes)
	}
	if got := strings.Join(result.Variables, ","); got != "region,age,sex" {
		t.Fatalf("variables=%q, want the order the margins were read in", got)
	}
	if math.Abs(result.Base-800) > 1e-9 {
		t.Fatalf("base=%.9f, want the design total of 800", result.Base)
	}
	if len(result.Weights) != f.Rows() {
		t.Fatalf("%d weights for %d respondents", len(result.Weights), f.Rows())
	}
	total := 0.0
	for i, w := range result.Weights {
		if w <= 0 || math.IsNaN(w) {
			t.Fatalf("the weight of respondent %d is %g", i+1, w)
		}
		total += w
	}
	if math.Abs(total-800) > 1e-6 {
		t.Fatalf("the weights add up to %.9f, want 800", total)
	}
	// Every level of every margin lands on its target share.
	for _, variable := range set.Variables() {
		target := set.Of(variable)
		totals, err := f.Totals(variable, result.Weights)
		if err != nil {
			t.Fatalf("Totals: %v", err)
		}
		for _, level := range target.Levels() {
			share, _ := target.Share(level)
			at := f.LevelIndex(variable, level)
			if at < 0 {
				t.Fatalf("%s has no level %s", variable, level)
			}
			if got := totals[at] / total; math.Abs(got-share) > 1e-6 {
				t.Fatalf("%s=%s came out at %.6f, want %.6f", variable, level, got, share)
			}
		}
	}
	// The passes close in on the answer rather than wandering.
	for i := 1; i < len(result.History); i++ {
		if result.History[i] > result.History[i-1] {
			t.Fatalf("pass %d moved further away: %v", i+1, result.History)
		}
	}
	worst, where, err := Deviation(f, set, result.Weights)
	if err != nil {
		t.Fatalf("Deviation: %v", err)
	}
	if worst > Tolerance {
		t.Fatalf("the widest gap is %g at %s, above the tolerance", worst, where)
	}
	rendered := result.Render()
	for _, want := range []string{"region, age, sex", "settled after", "base      800.0000"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the rendering says nothing about %q:\n%s", want, rendered)
		}
	}
}

func TestRakeIsDeterministic(t *testing.T) {
	f, set, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	first, err := Run(f, set)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	second, err := Run(f, set)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if first.Passes != second.Passes {
		t.Fatalf("%d passes then %d", first.Passes, second.Passes)
	}
	for i := range first.Weights {
		if first.Weights[i] != second.Weights[i] {
			t.Fatalf("respondent %d weighed %g then %g", i+1, first.Weights[i], second.Weights[i])
		}
	}
	// A run does not write into the design weights it started from.
	for _, w := range f.DesignWeights() {
		if w != 1 {
			t.Fatalf("the design weights were rewritten: %g", w)
		}
	}
}

func TestASampleAlreadyOnItsMarginsIsLeftAlone(t *testing.T) {
	f, err := frame.ParseString("even.dat",
		"# count: n\nregion sex n\nnorth female 25\nnorth male 25\nsouth female 25\nsouth male 25\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	set, err := margin.ParseString("even.margins",
		"region north 0.5\nregion south 0.5\nsex female 0.5\nsex male 0.5\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := Run(f, set)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Converged || result.Passes != 1 {
		t.Fatalf("converged=%v after %d passes", result.Converged, result.Passes)
	}
	for i, w := range result.Weights {
		if math.Abs(w-1) > 1e-12 {
			t.Fatalf("respondent %d was given a weight of %g", i+1, w)
		}
	}
}

// TestRakeDoesNotSettleOnTargetsThatContradictEachOther covers margins that
// cannot all be true at once. Raking scales one margin at a time to the design
// total, so margins that stand for populations of different sizes pull against
// each other for ever; the run has to say so rather than hand back the weights it
// happened to be holding when it gave up.
func TestRakeDoesNotSettleOnTargetsThatContradictEachOther(t *testing.T) {
	f, _, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	set, err := margin.ParseString("short.margins",
		"region north 0.2\nregion south 0.2\nregion east 0.3\nregion west 0.2\n"+
			"age 18-34 0.34\nage 35-54 0.35\nage 55+ 0.31\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := Run(f, set)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Converged {
		t.Fatalf("a run against margins summing to 0.9 and 1.0 reported that it settled")
	}
	if result.Passes != MaxPasses {
		t.Fatalf("the run gave up after %d passes, want %d", result.Passes, MaxPasses)
	}
	if result.Deviation < 0.01 {
		t.Fatalf("the widest gap is only %g", result.Deviation)
	}
	if result.Worst == "" {
		t.Fatalf("the run did not say which margin it could not reach")
	}
	rendered := result.Render()
	if !strings.Contains(rendered, "did not settle") || !strings.Contains(rendered, result.Worst) {
		t.Fatalf("the rendering hides the failure:\n%s", rendered)
	}
}

func TestRakeRefusesWhatItCannotDo(t *testing.T) {
	f, _, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	set, err := margin.ParseString("absent.margins", "colour red 0.5\ncolour blue 0.5\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Run(f, set); err == nil || !strings.Contains(err.Error(), "is not a variable") {
		t.Fatalf("a margin on a variable that is not there gave %v", err)
	}

	gappy, err := frame.ParseString("gappy.dat",
		"# missing: -\n# count: n\nregion n\nnorth 30\n- 20\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	set, err = margin.ParseString("region.margins", "region north 1.0\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Run(gappy, set); err == nil ||
		!strings.Contains(err.Error(), "20 respondents have no answer") {
		t.Fatalf("a margin on a variable with gaps gave %v", err)
	}

	partial, err := margin.ParseString("partial.margins", "region north 1.0\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Run(f, partial); err == nil ||
		!strings.Contains(err.Error(), "does not cover the level") {
		t.Fatalf("a margin that misses a level gave %v", err)
	}

	// A category the survey met nobody in cannot be weighted up to a share of the
	// population, however small that share is.
	empty, err := frame.ParseString("empty.dat", "# count: n\nregion n\nnorth 30\nsouth 0\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	set, err = margin.ParseString("both.margins", "region north 0.7\nregion south 0.3\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Run(empty, set); err == nil ||
		!strings.Contains(err.Error(), "no respondent is recorded at region=south") {
		t.Fatalf("an empty category gave %v", err)
	}
}

func TestDeviationRefusesWeightsThatAddUpToNothing(t *testing.T) {
	f, set, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, _, err := Deviation(f, set, make([]float64, f.Rows())); err == nil {
		t.Fatalf("weights of nought were accepted")
	}
}
