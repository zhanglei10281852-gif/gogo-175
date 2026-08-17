package report

import (
	"strings"
	"testing"

	"rimweight/internal/dataset"
	"rimweight/internal/frame"
	"rimweight/internal/margin"
	"rimweight/internal/rake"
	"rimweight/internal/weight"
)

func load(t *testing.T, name string) (*frame.Frame, *margin.Set) {
	t.Helper()
	f, set, err := dataset.Load(name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return f, set
}

func TestSurveyDescribesTheDataAndIndexesIt(t *testing.T) {
	f, _ := load(t, "omnibus")
	text := Survey(f)
	for _, want := range []string{
		"survey    National omnibus, wave 14",
		"cases     800 respondents",
		"region              4        0",
		"codebook (categories in alphabetical order)",
		"region         east                196     24.50",
		"region         north               280     35.00",
		"brand          gamma               200     25.00",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the survey report says nothing about %q:\n%s", want, text)
		}
	}
	// The codebook is alphabetical, so east comes before north in it.
	east, north := strings.Index(text, "region         east"), strings.Index(text, "region         north")
	if east < 0 || north < 0 || east > north {
		t.Fatalf("the codebook is not in alphabetical order:\n%s", text)
	}
	// Printing an alphabetical index does not renumber the data set, whose level
	// order is what the margins and the crosstabs are lined up on.
	if got := strings.Join(f.Levels("region"), ","); got != "north,south,east,west" {
		t.Fatalf("after the report the region levels read %q", got)
	}
	for i, level := range f.Levels("region") {
		if f.LevelIndex("region", level) != i {
			t.Fatalf("%s is at position %d but numbered %d", level, i, f.LevelIndex("region", level))
		}
	}
	if got := f.Counts("region")[0]; got != 280 {
		t.Fatalf("the first region now counts %d, want the 280 in the north", got)
	}
}

func TestCodebookCountsMissingAnswers(t *testing.T) {
	f, err := frame.ParseString("gappy.dat",
		"# missing: -\n# count: n\nregion n\nnorth 30\nsouth 10\n- 20\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	text := Codebook(f)
	for _, want := range []string{"north", "south", "(no answer)", "20"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the codebook says nothing about %q:\n%s", want, text)
		}
	}
}

func TestMarginsShowsHowFarTheSampleSitsFromThePopulation(t *testing.T) {
	f, set := load(t, "omnibus")
	text := Margins(set, f)
	for _, want := range []string{
		"margins   Census mid-year estimates",
		"region         north              31.00     35.00     -4.00",
		"age            55+                31.00     23.62     +7.38",
		"sex            female             51.00     57.88     -6.87",
		"total             100.00",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the margin report says nothing about %q:\n%s", want, text)
		}
	}
	// brand has no margin, so it is not in the table at all.
	if strings.Contains(text, "brand") {
		t.Fatalf("a variable with no margin appeared in the margin report:\n%s", text)
	}
}

func TestMarginsOnAVariableTheDataDoesNotHave(t *testing.T) {
	f, _ := load(t, "omnibus")
	set, err := margin.ParseString("odd.margins", "colour red 0.5\ncolour blue 0.5\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	text := Margins(set, f)
	if !strings.Contains(text, "not in the data") {
		t.Fatalf("a margin on a variable the data does not have was printed as though it fitted:\n%s", text)
	}
}

func TestAchievedHoldsTheWeightedSharesAgainstTheTargets(t *testing.T) {
	f, set := load(t, "omnibus")
	result, err := rake.Run(f, set)
	if err != nil {
		t.Fatalf("rake: %v", err)
	}
	text, landed, err := Achieved(f, set, result.Weights, AchievedTolerance)
	if err != nil {
		t.Fatalf("Achieved: %v", err)
	}
	if !landed {
		t.Fatalf("a settled run was reported as missing its margins:\n%s", text)
	}
	if strings.Contains(text, "MISSED") {
		t.Fatalf("a settled run has a missed margin:\n%s", text)
	}
	for _, want := range []string{
		"achieved margins",
		"region         north              31.00     31.00",
		"age            55+                31.00     31.00",
		"every margin landed",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, text)
		}
	}

	// The unweighted sample is a long way from the same targets, and the report
	// says which levels miss.
	text, landed, err = Achieved(f, set, f.DesignWeights(), AchievedTolerance)
	if err != nil {
		t.Fatalf("Achieved: %v", err)
	}
	if landed {
		t.Fatalf("the unweighted sample was reported as being on its margins:\n%s", text)
	}
	if strings.Count(text, "MISSED") < 6 {
		t.Fatalf("only %d margins were flagged:\n%s", strings.Count(text, "MISSED"), text)
	}
	if !strings.Contains(text, "do not match the targets") {
		t.Fatalf("the report does not say the margins were missed:\n%s", text)
	}
	// A tolerance wide enough to cover the gap accepts the same weights.
	_, landed, err = Achieved(f, set, f.DesignWeights(), 0.1)
	if err != nil {
		t.Fatalf("Achieved: %v", err)
	}
	if !landed {
		t.Fatalf("a tolerance of ten points still called the sample off its margins")
	}
}

func TestAchievedRefusesWeightsItCannotUse(t *testing.T) {
	f, set := load(t, "omnibus")
	if _, _, err := Achieved(f, set, make([]float64, f.Rows()), AchievedTolerance); err == nil {
		t.Fatalf("weights of nought were accepted")
	}
}

func TestSharesCarryAConfidenceInterval(t *testing.T) {
	f, set := load(t, "omnibus")
	result, err := rake.Run(f, set)
	if err != nil {
		t.Fatalf("rake: %v", err)
	}
	summary, err := weight.Summarise(result.Weights)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	text, err := Shares(f, "brand", result.Weights, summary)
	if err != nil {
		t.Fatalf("Shares: %v", err)
	}
	for _, want := range []string{
		"shares of brand at 95% confidence",
		"alpha",
		"beta",
		"gamma",
		"unwtd %",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the share report says nothing about %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "on 755.6 effective interviews") {
		t.Fatalf("the report does not quote the effective sample size:\n%s", text)
	}
	if _, err := Shares(f, "colour", result.Weights, summary); err == nil {
		t.Fatalf("a variable that is not there was accepted")
	}
}

func TestWeightingPutsTheRunAndItsCostTogether(t *testing.T) {
	f, set := load(t, "omnibus")
	result, err := rake.Run(f, set)
	if err != nil {
		t.Fatalf("rake: %v", err)
	}
	summary, err := weight.Summarise(result.Weights)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	text := Weighting(result, summary)
	for _, want := range []string{"settled after", "base      800.0000", "deff", "neff"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the weighting report says nothing about %q:\n%s", want, text)
		}
	}
}
