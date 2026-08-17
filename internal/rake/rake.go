// Package rake fits survey weights to a set of population margins.
//
// The method is iterative proportional fitting, which pollsters call rim
// weighting: take one margin at a time and scale the weight of everybody at each
// level of it until that level carries the share of the population it should,
// then move to the next margin, and go round again. Fixing one margin disturbs
// the ones already done, so the passes have to be repeated; what makes the thing
// work is that each pass moves every margin closer, and for margins that are
// consistent with one another the process settles.
//
// It settles on the margins, not on the joint distribution. Nothing here invents
// information: the weights are the least the sample can be stretched by to carry
// the margins it was given, and if the sample has nobody at some level of a
// margin, no amount of stretching will produce them.
package rake

import (
	"fmt"
	"math"
	"strings"

	"rimweight/internal/frame"
	"rimweight/internal/margin"
)

// MaxPasses is how many times the margins are gone round before the run is given
// up on. Consistent margins on a sample of any ordinary shape settle in a couple
// of dozen; a run that is still moving after this many is not going to stop.
const MaxPasses = 200

// Tolerance is how close every level of every margin has to come to its target
// share before the run is called settled. It is expressed as a share, so 1e-6 is
// a ten-thousandth of a percentage point.
const Tolerance = 1e-6

// Result is what a weighting run produced.
type Result struct {
	// Weights is the final weight of each respondent, in frame row order.
	Weights []float64
	// Variables is the margins the run worked through, in the order it used.
	Variables []string
	// Passes is how many times the margins were gone round.
	Passes int
	// Converged says whether the run settled inside the tolerance.
	Converged bool
	// Deviation is the widest gap left between an achieved share and its target.
	Deviation float64
	// Worst names the level that gap is at.
	Worst string
	// Base is the weighted total, which the run holds at the design total.
	Base float64
	// History is the widest gap after each pass, which is what shows whether a
	// run that did not settle was closing in or going round in circles.
	History []float64
}

// Render prints how the run went.
func (r *Result) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "margins   %s\n", strings.Join(r.Variables, ", "))
	if r.Converged {
		fmt.Fprintf(&b, "raking    settled after %d passes, worst margin off by %.2e\n",
			r.Passes, r.Deviation)
	} else {
		fmt.Fprintf(&b, "raking    did not settle in %d passes, worst margin off by %.4f at %s\n",
			r.Passes, r.Deviation, r.Worst)
	}
	fmt.Fprintf(&b, "base      %.4f\n", r.Base)
	if len(r.History) > 0 {
		shown := r.History
		if len(shown) > 6 {
			shown = append(append([]float64{}, shown[:3]...), shown[len(shown)-3:]...)
		}
		parts := make([]string, 0, len(shown))
		for _, d := range shown {
			parts = append(parts, fmt.Sprintf("%.2e", d))
		}
		if len(r.History) > 6 {
			fmt.Fprintf(&b, "passes    %s ... %s\n",
				strings.Join(parts[:3], " "), strings.Join(parts[3:], " "))
		} else {
			fmt.Fprintf(&b, "passes    %s\n", strings.Join(parts, " "))
		}
	}
	return b.String()
}

// Run rakes the frame to the margins. The margins should already have been
// checked against the frame; what is checked here is only what the arithmetic
// itself cannot survive.
func Run(f *frame.Frame, set *margin.Set) (*Result, error) {
	variables := set.Variables()
	if len(variables) == 0 {
		return nil, fmt.Errorf("there are no margins to rake to")
	}
	for _, variable := range variables {
		if !f.Has(variable) {
			return nil, fmt.Errorf("%s has a margin but is not a variable in %s", variable, f.Name)
		}
		if missing := f.Missing(variable); missing > 0 {
			return nil, fmt.Errorf("%s cannot be raked on: %d respondents have no answer on it",
				variable, missing)
		}
	}

	weights := f.DesignWeights()
	base := 0.0
	for _, w := range weights {
		base += w
	}
	if base <= 0 {
		return nil, fmt.Errorf("the design weights add up to %g, so there is nothing to rake", base)
	}

	// The rows at each level are looked up once. Every pass walks the same lists.
	type cell struct {
		level string
		rows  []int
		share float64
	}
	plan := make([][]cell, 0, len(variables))
	for _, variable := range variables {
		target := set.Of(variable)
		levels := f.Levels(variable)
		cells := make([]cell, 0, len(levels))
		for i, level := range levels {
			rows := f.RowsAt(variable, i)
			if len(rows) == 0 {
				return nil, fmt.Errorf("no respondent is recorded at %s=%s, so no weight can carry it to its target share",
					variable, level)
			}
			share, ok := target.Share(level)
			if !ok {
				return nil, fmt.Errorf("the margin for %s does not cover the level %q", variable, level)
			}
			cells = append(cells, cell{level: level, rows: rows, share: share})
		}
		plan = append(plan, cells)
	}

	result := &Result{Variables: variables, Base: base}
	for pass := 1; pass <= MaxPasses; pass++ {
		for _, cells := range plan {
			for _, c := range cells {
				held := 0.0
				for _, row := range c.rows {
					held += weights[row]
				}
				if held <= 0 {
					return nil, fmt.Errorf("the weight at %s has fallen to %g, so it cannot be scaled",
						c.level, held)
				}
				factor := c.share * base / held
				for _, row := range c.rows {
					weights[row] *= factor
				}
			}
		}
		worst, where, err := Deviation(f, set, weights)
		if err != nil {
			return nil, err
		}
		result.Passes = pass
		result.Deviation = worst
		result.Worst = where
		result.History = append(result.History, worst)
		if worst <= Tolerance {
			result.Converged = true
			break
		}
	}
	result.Weights = weights
	return result, nil
}

// Deviation is the widest gap between an achieved share and its target, together
// with the level that gap is at. It is what decides whether a run has settled.
func Deviation(f *frame.Frame, set *margin.Set, weights []float64) (float64, string, error) {
	base := 0.0
	for _, w := range weights {
		base += w
	}
	if base <= 0 {
		return 0, "", fmt.Errorf("the weights add up to %g", base)
	}
	worst, where := 0.0, ""
	for _, variable := range set.Variables() {
		target := set.Of(variable)
		totals, err := f.Totals(variable, weights)
		if err != nil {
			return 0, "", err
		}
		for i, level := range f.Levels(variable) {
			share, ok := target.Share(level)
			if !ok {
				return 0, "", fmt.Errorf("the margin for %s does not cover the level %q", variable, level)
			}
			if gap := math.Abs(totals[i]/base - share); gap > worst {
				worst, where = gap, fmt.Sprintf("%s=%s", variable, level)
			}
		}
	}
	return worst, where, nil
}
