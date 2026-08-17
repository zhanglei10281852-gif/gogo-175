package weight

import (
	"math"
	"strings"
	"testing"
)

func TestSummariseUniformWeights(t *testing.T) {
	weights := []float64{1, 1, 1, 1, 1, 1}
	s, err := Summarise(weights)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if s.N != 6 || s.Base != 6 || s.Mean != 1 || s.Min != 1 || s.Max != 1 || s.Median != 1 {
		t.Fatalf("%+v", s)
	}
	if math.Abs(s.Deff-1) > 1e-12 || math.Abs(s.Neff-6) > 1e-12 || math.Abs(s.Efficiency-1) > 1e-12 {
		t.Fatalf("equal weights cost precision: deff=%g neff=%g", s.Deff, s.Neff)
	}
	if !strings.Contains(s.Verdict(), "barely any loss") {
		t.Fatalf("verdict=%q", s.Verdict())
	}
}

func TestSummariseUnequalWeights(t *testing.T) {
	// Base 8, sum of squares 22, so the design effect is 4*22/64.
	s, err := Summarise([]float64{1, 1, 2, 4})
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if s.N != 4 || math.Abs(s.Base-8) > 1e-12 || math.Abs(s.Mean-2) > 1e-12 {
		t.Fatalf("%+v", s)
	}
	if math.Abs(s.Min-1) > 1e-12 || math.Abs(s.Max-4) > 1e-12 || math.Abs(s.Ratio-4) > 1e-12 {
		t.Fatalf("min=%g max=%g ratio=%g", s.Min, s.Max, s.Ratio)
	}
	if math.Abs(s.Median-1.5) > 1e-12 {
		t.Fatalf("median=%g, want 1.5", s.Median)
	}
	if math.Abs(s.Deff-1.375) > 1e-12 {
		t.Fatalf("deff=%.12g, want 1.375", s.Deff)
	}
	if math.Abs(s.Neff-64.0/22.0) > 1e-12 {
		t.Fatalf("neff=%.12g, want %.12g", s.Neff, 64.0/22.0)
	}
	if math.Abs(s.Deff*s.Neff-float64(s.N)) > 1e-12 {
		t.Fatalf("deff times neff is %g, want the number of cases", s.Deff*s.Neff)
	}
	deff, err := Deff([]float64{1, 1, 2, 4})
	if err != nil || math.Abs(deff-s.Deff) > 1e-12 {
		t.Fatalf("Deff=%g err=%v", deff, err)
	}
	neff, err := Neff([]float64{1, 1, 2, 4})
	if err != nil || math.Abs(neff-s.Neff) > 1e-12 {
		t.Fatalf("Neff=%g err=%v", neff, err)
	}
	// The wording gets stronger as the weights spread out.
	spread, err := Summarise([]float64{1, 1, 1, 20})
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if spread.Deff <= s.Deff {
		t.Fatalf("a wider spread gave a smaller design effect: %g then %g", s.Deff, spread.Deff)
	}
	if spread.Verdict() == s.Verdict() {
		t.Fatalf("both spreads read the same: %q", spread.Verdict())
	}
	rendered := s.Render()
	for _, want := range []string{"cases     4", "base", "weights", "deff", "neff"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the rendering says nothing about %q:\n%s", want, rendered)
		}
	}
}

func TestSummariseRefusesWeightsItCannotUse(t *testing.T) {
	cases := []struct {
		name    string
		weights []float64
	}{
		{"none at all", nil},
		{"a weight of nought", []float64{1, 0, 1}},
		{"a negative weight", []float64{1, -2, 1}},
		{"a weight that is not a number", []float64{1, math.NaN(), 1}},
		{"an infinite weight", []float64{1, math.Inf(1), 1}},
	}
	for _, c := range cases {
		if _, err := Summarise(c.weights); err == nil {
			t.Errorf("%s was accepted", c.name)
		}
	}
}

// TestTrimHoldsTheBase covers what trimming must not change. Capping the largest
// weights takes weight out of the sample, and it has to be handed back to
// everybody else: the weighted base is the population the survey stands for, and
// every figure quoted off the survey is a share of it.
func TestTrimHoldsTheBase(t *testing.T) {
	weights := []float64{
		0.62, 0.71, 0.78, 0.85, 0.90, 0.94, 0.98, 1.00, 1.02, 1.06,
		1.11, 1.18, 1.26, 1.35, 1.47, 1.62, 1.81, 2.05, 2.36, 2.93,
	}
	before := 0.0
	for _, w := range weights {
		before += w
	}

	report, err := Trim(weights, 1.5)
	if err != nil {
		t.Fatalf("Trim: %v", err)
	}
	if math.Abs(report.BaseBefore-before) > 1e-12 {
		t.Fatalf("base before=%.12g, want %.12g", report.BaseBefore, before)
	}
	if math.Abs(report.BaseAfter-before) > 1e-9 {
		t.Fatalf("trimming left the base at %.9f instead of %.9f", report.BaseAfter, before)
	}
	if math.Abs(report.Lost()) > 1e-9 {
		t.Fatalf("trimming lost %.9f of the base", report.Lost())
	}
	if !report.HeldBase() {
		t.Fatalf("HeldBase is false although the base is %.9f of %.9f",
			report.BaseAfter, report.BaseBefore)
	}
	total := 0.0
	for _, w := range report.Weights {
		total += w
	}
	if math.Abs(total-before) > 1e-9 {
		t.Fatalf("the trimmed weights add up to %.9f, want %.9f", total, before)
	}

	// The cap is respected, in the weight it works out to.
	limit := 1.5 * before / float64(len(weights))
	if math.Abs(report.Limit-limit) > 1e-12 {
		t.Fatalf("limit=%.12g, want %.12g", report.Limit, limit)
	}
	for i, w := range report.Weights {
		if w > limit*(1+1e-9) {
			t.Fatalf("respondent %d still weighs %.9f, above the limit of %.9f", i+1, w, limit)
		}
		if w <= 0 {
			t.Fatalf("respondent %d weighs %g", i+1, w)
		}
	}
	if report.Capped < 1 || report.Capped >= len(weights) {
		t.Fatalf("%d of %d weights were capped", report.Capped, len(weights))
	}
	if report.Passes < 1 {
		t.Fatalf("the trim reported %d passes", report.Passes)
	}

	// What was taken off the top went to the others, so nobody who was under the
	// cap came out with less than they went in with.
	for i, w := range report.Weights {
		if weights[i] <= limit && w < weights[i]-1e-12 {
			t.Fatalf("respondent %d went in at %g and came out at %g", i+1, weights[i], w)
		}
	}
	// The original weights are untouched.
	if math.Abs(weights[len(weights)-1]-2.93) > 1e-12 {
		t.Fatalf("Trim wrote into the weights it was given: %g", weights[len(weights)-1])
	}
	// Trimming again at the same cap has nothing left to do.
	again, err := Trim(report.Weights, 1.5)
	if err != nil {
		t.Fatalf("Trim: %v", err)
	}
	if again.Capped != 0 {
		t.Fatalf("trimming the trimmed weights capped %d more", again.Capped)
	}
	if math.Abs(again.BaseAfter-before) > 1e-9 {
		t.Fatalf("the second trim left the base at %.9f", again.BaseAfter)
	}
	// A tighter cap bites harder and still holds the base.
	tight, err := Trim(weights, 1.1)
	if err != nil {
		t.Fatalf("Trim: %v", err)
	}
	if tight.Capped <= report.Capped {
		t.Fatalf("a cap of 1.1 capped %d weights and a cap of 1.5 capped %d",
			tight.Capped, report.Capped)
	}
	if !tight.HeldBase() || math.Abs(tight.BaseAfter-before) > 1e-9 {
		t.Fatalf("the tighter trim left the base at %.9f instead of %.9f", tight.BaseAfter, before)
	}
	// Trimming can only reduce the spread of the weights.
	loose, err := Summarise(report.Weights)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	original, err := Summarise(weights)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if loose.Deff >= original.Deff {
		t.Fatalf("trimming raised the design effect from %g to %g", original.Deff, loose.Deff)
	}
	if loose.Neff <= original.Neff {
		t.Fatalf("trimming lowered the effective sample size from %g to %g",
			original.Neff, loose.Neff)
	}
	rendered := report.Render()
	if !strings.Contains(rendered, "capped") || !strings.Contains(rendered, "before") {
		t.Fatalf("the rendering is missing:\n%s", rendered)
	}
	if strings.Contains(rendered, "WARNING") {
		t.Fatalf("a trim that held the base warned about it:\n%s", rendered)
	}
}

func TestTrimLeavesTightWeightsAlone(t *testing.T) {
	weights := []float64{0.95, 1.0, 1.02, 1.03}
	report, err := Trim(weights, 2.0)
	if err != nil {
		t.Fatalf("Trim: %v", err)
	}
	if report.Capped != 0 || report.Passes != 0 {
		t.Fatalf("capped=%d passes=%d", report.Capped, report.Passes)
	}
	for i, w := range report.Weights {
		if w != weights[i] {
			t.Fatalf("respondent %d went in at %g and came out at %g", i+1, weights[i], w)
		}
	}
	if !report.HeldBase() {
		t.Fatalf("HeldBase is false for a trim that did nothing")
	}
}

func TestTrimRefusesACapItCannotUse(t *testing.T) {
	for _, ceiling := range []float64{1, 0.9, 0, -2} {
		if _, err := Trim([]float64{1, 2, 3}, ceiling); err == nil ||
			!strings.Contains(err.Error(), "more than one mean weight") {
			t.Errorf("a cap of %g gave %v", ceiling, err)
		}
	}
	if _, err := Trim(nil, 1.5); err == nil {
		t.Errorf("no weights at all were accepted")
	}
	if _, err := Trim([]float64{1, 0, 3}, 1.5); err == nil {
		t.Errorf("a weight of nought was accepted")
	}
}

func TestMarginOfError(t *testing.T) {
	// Half a share on a thousand effective interviews at 1.96 is about 3.1 points.
	got, err := MarginOfError(1000, 0.5, 1.959963985)
	if err != nil {
		t.Fatalf("MarginOfError: %v", err)
	}
	if math.Abs(got-0.030996) > 1e-5 {
		t.Fatalf("margin of error=%.6f, want about 0.030996", got)
	}
	// It is widest at a half and narrows towards the ends.
	previous := 0.0
	for _, share := range []float64{0.01, 0.1, 0.25, 0.5} {
		got, err := MarginOfError(1000, share, 1.96)
		if err != nil {
			t.Fatalf("MarginOfError: %v", err)
		}
		if got <= previous {
			t.Fatalf("the interval at %g is %g, no wider than the one before", share, got)
		}
		previous = got
	}
	if a, _ := MarginOfError(1000, 0.3, 1.96); a == 0 {
		t.Fatalf("the interval at 0.3 is nought")
	}
	// Four times the sample halves the interval.
	small, _ := MarginOfError(250, 0.5, 1.96)
	large, _ := MarginOfError(1000, 0.5, 1.96)
	if math.Abs(small-2*large) > 1e-12 {
		t.Fatalf("%g on 250 against %g on 1000", small, large)
	}
	if _, err := MarginOfError(0, 0.5, 1.96); err == nil {
		t.Errorf("no effective sample was accepted")
	}
	if _, err := MarginOfError(100, 1.5, 1.96); err == nil {
		t.Errorf("a share above one was accepted")
	}
	if _, err := MarginOfError(100, 0.5, 0); err == nil {
		t.Errorf("a multiplier of nought was accepted")
	}
}
