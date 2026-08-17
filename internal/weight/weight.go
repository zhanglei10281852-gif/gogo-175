// Package weight judges a set of survey weights and trims them.
//
// Weights buy representativeness with precision. A sample where one respondent
// counts for four of another is carrying most of its information in a few cases,
// and the interval round every figure computed from it is wider than the number
// of interviews suggests. The design effect measures that loss, the effective
// sample size expresses it in interviews, and trimming trades a little of the
// representativeness back for it.
//
// Trimming has one rule that is easy to lose: pulling the largest weights down
// takes weight out of the sample, and it has to be given back to everybody else.
// A trim that does not put it back leaves the survey estimating a population
// smaller than the one it was weighted to, and every margin it was raked to is
// wrong again.
package weight

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// TrimPasses bounds the trimming loop. Capping the top weights and handing what
// was taken back to the others can push a weight that was just under the ceiling
// over it, so the two steps are repeated; a handful of passes settles any
// ordinary set of weights.
const TrimPasses = 50

// TrimSlack is the relative slack allowed when deciding whether a weight is over
// the ceiling, so that a weight sitting exactly on it is not chased forever.
const TrimSlack = 1e-12

// Summary is what a set of weights looks like.
type Summary struct {
	N          int
	Base       float64
	Mean       float64
	Min        float64
	Max        float64
	Median     float64
	Ratio      float64
	Deff       float64
	Neff       float64
	Efficiency float64
}

// Summarise measures a set of weights.
func Summarise(weights []float64) (Summary, error) {
	if len(weights) == 0 {
		return Summary{}, fmt.Errorf("there are no weights to summarise")
	}
	s := Summary{N: len(weights), Min: math.Inf(1), Max: math.Inf(-1)}
	sumSquares := 0.0
	for i, w := range weights {
		if math.IsNaN(w) || math.IsInf(w, 0) {
			return Summary{}, fmt.Errorf("the weight of respondent %d is %g", i+1, w)
		}
		if w <= 0 {
			return Summary{}, fmt.Errorf("the weight of respondent %d is %g; a weight must be positive", i+1, w)
		}
		s.Base += w
		sumSquares += w * w
		s.Min = math.Min(s.Min, w)
		s.Max = math.Max(s.Max, w)
	}
	s.Mean = s.Base / float64(s.N)
	s.Ratio = s.Max / s.Min
	s.Deff = float64(s.N) * sumSquares / (s.Base * s.Base)
	s.Neff = s.Base * s.Base / sumSquares
	s.Efficiency = s.Neff / float64(s.N)

	sorted := make([]float64, len(weights))
	copy(sorted, weights)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		s.Median = sorted[middle]
	} else {
		s.Median = (sorted[middle-1] + sorted[middle]) / 2
	}
	return s, nil
}

// Verdict puts the design effect in the words a report uses.
func (s Summary) Verdict() string {
	switch {
	case s.Deff < 1.05:
		return "(barely any loss of precision)"
	case s.Deff < 1.25:
		return "(a mild loss of precision)"
	case s.Deff < 1.6:
		return "(a real loss of precision; consider trimming)"
	case s.Deff < 2.5:
		return "(a heavy loss of precision; trimming is advisable)"
	default:
		return "(the weights are carrying most of the estimate; look at the design)"
	}
}

// Render prints the summary.
func (s Summary) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "cases     %d\n", s.N)
	fmt.Fprintf(&b, "base      %.4f weighted\n", s.Base)
	fmt.Fprintf(&b, "weights   min %.4f  median %.4f  mean %.4f  max %.4f  max/min %.3f\n",
		s.Min, s.Median, s.Mean, s.Max, s.Ratio)
	fmt.Fprintf(&b, "deff      %.4f %s\n", s.Deff, s.Verdict())
	fmt.Fprintf(&b, "neff      %.2f of %d interviews (%.1f%% efficiency)\n",
		s.Neff, s.N, 100*s.Efficiency)
	return b.String()
}

// Deff is the design effect of a set of weights, the factor by which their
// variation inflates the variance of an estimate.
func Deff(weights []float64) (float64, error) {
	s, err := Summarise(weights)
	if err != nil {
		return 0, err
	}
	return s.Deff, nil
}

// Neff is the effective sample size, the number of unweighted interviews that
// would carry as much information as these weighted ones.
func Neff(weights []float64) (float64, error) {
	s, err := Summarise(weights)
	if err != nil {
		return 0, err
	}
	return s.Neff, nil
}

// BaseSlack is the relative movement allowed in the weighted base before
// trimming is judged to have lost some of it.
const BaseSlack = 1e-9

// TrimReport is what a trim did.
type TrimReport struct {
	// Weights is the trimmed weights.
	Weights []float64
	// Ceiling is the cap as a multiple of the mean weight, Limit the weight it
	// works out to.
	Ceiling float64
	Limit   float64
	// Capped is how many weights were pulled down, Passes how many rounds of
	// capping it took.
	Capped int
	Passes int
	// BaseBefore and BaseAfter are the weighted total either side of the trim.
	// They should be the same number.
	BaseBefore float64
	BaseAfter  float64
}

// Lost is how much of the weighted base the trim did not give back.
func (t TrimReport) Lost() float64 { return t.BaseBefore - t.BaseAfter }

// HeldBase reports whether the trim left the weighted base where it found it,
// which is the one thing trimming must not change.
func (t TrimReport) HeldBase() bool {
	return math.Abs(t.Lost()) <= BaseSlack*math.Max(1, math.Abs(t.BaseBefore))
}

// Render prints what the trim did.
func (t TrimReport) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "trim      capped %d of %d weights at %.4f mean weights (a weight of %.4f)\n",
		t.Capped, len(t.Weights), t.Ceiling, t.Limit)
	word := "passes"
	if t.Passes == 1 {
		word = "pass"
	}
	fmt.Fprintf(&b, "trim      base %.4f before, %.4f after, in %d %s\n",
		t.BaseBefore, t.BaseAfter, t.Passes, word)
	if !t.HeldBase() {
		fmt.Fprintf(&b, "trim      WARNING %.4f of the base (%.2f%%) was taken off the top and not given back\n",
			t.Lost(), 100*t.Lost()/t.BaseBefore)
	}
	return b.String()
}

// Trim caps the weights at a multiple of the mean weight and hands what was
// taken off back to everybody else, so that the weighted base is left where it
// was.
//
// The ceiling is a multiple of the mean rather than an absolute weight, because
// the mean depends on the design total and a rule written in multiples of it
// carries from one survey to the next.
func Trim(weights []float64, ceiling float64) (TrimReport, error) {
	if len(weights) == 0 {
		return TrimReport{}, fmt.Errorf("there are no weights to trim")
	}
	if !(ceiling > 1) {
		return TrimReport{}, fmt.Errorf("the cap is %g; it has to be more than one mean weight, or every weight is capped", ceiling)
	}
	base := 0.0
	for i, w := range weights {
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return TrimReport{}, fmt.Errorf("the weight of respondent %d is %g", i+1, w)
		}
		base += w
	}
	out := make([]float64, len(weights))
	copy(out, weights)
	limit := ceiling * base / float64(len(out))
	capped := make([]bool, len(out))
	passes := 0
	for pass := 0; pass < TrimPasses; pass++ {
		over := false
		for i, w := range out {
			if w > limit*(1+TrimSlack) {
				out[i] = limit
				capped[i] = true
				over = true
			}
		}
		if !over {
			break
		}
		passes = pass + 1
		// What was taken off the top has to be spread over the rest, or the
		// sample is left standing for a smaller population than it was weighted
		// to and every margin it was raked to is out again.
		held := 0.0
		for _, w := range out {
			held += w
		}
		if held <= 0 {
			return TrimReport{}, fmt.Errorf("trimming took the whole base away")
		}
		scale := base / held
		for i := range out {
			out[i] *= scale
		}
	}
	report := TrimReport{
		Weights:    out,
		Ceiling:    ceiling,
		Limit:      limit,
		Passes:     passes,
		BaseBefore: base,
	}
	for _, was := range capped {
		if was {
			report.Capped++
		}
	}
	for _, w := range out {
		report.BaseAfter += w
	}
	return report, nil
}

// MarginOfError is the half-width of a confidence interval round a weighted
// share, computed on the effective sample size rather than the number of
// interviews.
func MarginOfError(neff, share, z float64) (float64, error) {
	if neff <= 0 {
		return 0, fmt.Errorf("the effective sample size is %g", neff)
	}
	if share < 0 || share > 1 {
		return 0, fmt.Errorf("a share of %g is not between 0 and 1", share)
	}
	if z <= 0 {
		return 0, fmt.Errorf("the multiplier is %g", z)
	}
	return z * math.Sqrt(share*(1-share)/neff), nil
}
