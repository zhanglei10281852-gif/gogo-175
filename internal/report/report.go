// Package report lays out what the analysis found.
//
// Nothing here computes anything that matters; it arranges figures other packages
// produced. The one thing it does insist on is that a weighted margin be checked
// by name rather than by position: a report that looks up a level's target the
// same way the weighting run looked it up would agree with the run whatever the
// run did, and would therefore be worth nothing as a check.
package report

import (
	"fmt"
	"math"
	"strings"

	"rimweight/internal/crosstab"
	"rimweight/internal/frame"
	"rimweight/internal/margin"
	"rimweight/internal/rake"
	"rimweight/internal/stat"
	"rimweight/internal/weight"
)

// AchievedTolerance is how far a weighted share may sit from its target before
// the report calls an untrimmed weighting run a failure. Raking settles to a
// ten-thousandth of a percentage point, so anything above this is not rounding.
const AchievedTolerance = 5e-4

// DriftTolerance is how far a weighted share may sit from its target once the
// weights have been trimmed. Capping the largest weights necessarily moves the
// margins a little; that is the trade trimming is, and two percentage points is
// as much of it as is worth accepting without saying so.
const DriftTolerance = 2e-2

// Confidence is the confidence level the reported intervals are built at.
const Confidence = 0.95

// Survey prints what the data set holds, then an index of the answer categories.
func Survey(f *frame.Frame) string {
	var b strings.Builder
	b.WriteString(f.Summary())
	b.WriteString("\n")
	b.WriteString(Codebook(f))
	return b.String()
}

// Codebook prints the answer categories of every variable in alphabetical order,
// which is how a reader looks one up. The order the data set keeps its levels in
// is a separate matter and is not disturbed by printing them sorted.
func Codebook(f *frame.Frame) string {
	var b strings.Builder
	fmt.Fprintf(&b, "codebook (categories in alphabetical order)\n")
	fmt.Fprintf(&b, "%-14s %-14s %8s %9s\n", "variable", "category", "cases", "%")
	total := float64(f.Rows())
	for _, variable := range f.Variables() {
		for _, level := range f.SortedLevels(variable) {
			at := f.LevelIndex(variable, level)
			counts := f.Counts(variable)
			cases := 0
			if at >= 0 && at < len(counts) {
				cases = counts[at]
			}
			fmt.Fprintf(&b, "%-14s %-14s %8d %9.2f\n", variable, level, cases, 100*float64(cases)/total)
		}
		if missing := f.Missing(variable); missing > 0 {
			fmt.Fprintf(&b, "%-14s %-14s %8d %9.2f\n", variable, "(no answer)", missing,
				100*float64(missing)/total)
		}
	}
	return b.String()
}

// Margins prints the population margins and how far the unweighted sample sits
// from them, which is the case for weighting at all.
func Margins(set *margin.Set, f *frame.Frame) string {
	var b strings.Builder
	fmt.Fprintf(&b, "margins   %s\n", set.Name)
	if set.About != "" {
		fmt.Fprintf(&b, "about     %s\n", set.About)
	}
	fmt.Fprintf(&b, "%-14s %-14s %9s %9s %9s\n",
		"variable", "category", "target %", "sample %", "gap")
	for _, variable := range set.Variables() {
		target := set.Of(variable)
		if !f.Has(variable) {
			fmt.Fprintf(&b, "%-14s %-14s %9s\n", variable, "(not in the data)", "-")
			continue
		}
		counts := f.Counts(variable)
		total := 0
		for _, c := range counts {
			total += c
		}
		for _, level := range target.Levels() {
			share, _ := target.Share(level)
			at := f.LevelIndex(variable, level)
			if at < 0 || total == 0 {
				fmt.Fprintf(&b, "%-14s %-14s %9.2f %9s %9s\n",
					variable, level, 100*share, "-", "-")
				continue
			}
			sample := float64(counts[at]) / float64(total)
			fmt.Fprintf(&b, "%-14s %-14s %9.2f %9.2f %+9.2f\n",
				variable, level, 100*share, 100*sample, 100*(share-sample))
		}
		fmt.Fprintf(&b, "%-14s %-14s %9.2f\n", "", "total", 100*target.Sum())
	}
	return b.String()
}

// Weighting prints how the run went and what the weights cost in precision.
func Weighting(result *rake.Result, summary weight.Summary) string {
	var b strings.Builder
	b.WriteString(result.Render())
	b.WriteString(summary.Render())
	return b.String()
}

// Achieved holds the weighted shares a run ended up with next to the targets it
// was aiming at, and says whether every one of them landed.
//
// Each level's target is looked up by name and its weighted total by the level
// number the data set gave it, so this table is a real check on the run rather
// than a restatement of it.
func Achieved(f *frame.Frame, set *margin.Set, weights []float64, tolerance float64) (string, bool, error) {
	base := 0.0
	for _, w := range weights {
		base += w
	}
	if base <= 0 {
		return "", false, fmt.Errorf("the weights add up to %g", base)
	}
	ok := true
	var b strings.Builder
	fmt.Fprintf(&b, "achieved margins (weighted share against target)\n")
	fmt.Fprintf(&b, "%-14s %-14s %9s %9s %9s %s\n",
		"variable", "category", "target %", "got %", "gap", "")
	for _, variable := range set.Variables() {
		target := set.Of(variable)
		totals, err := f.Totals(variable, weights)
		if err != nil {
			return "", false, err
		}
		for _, level := range target.Levels() {
			share, _ := target.Share(level)
			at := f.LevelIndex(variable, level)
			if at < 0 || at >= len(totals) {
				ok = false
				fmt.Fprintf(&b, "%-14s %-14s %9.2f %9s %9s %s\n",
					variable, level, 100*share, "-", "-", "no such category in the data")
				continue
			}
			got := totals[at] / base
			gap := got - share
			note := ""
			if math.Abs(gap) > tolerance {
				ok = false
				note = "MISSED"
			}
			fmt.Fprintf(&b, "%-14s %-14s %9.2f %9.2f %+9.2f %s\n",
				variable, level, 100*share, 100*got, 100*gap, note)
		}
	}
	if ok {
		fmt.Fprintf(&b, "check     every margin landed inside %.4f%%\n", 100*tolerance)
	} else {
		fmt.Fprintf(&b, "check     the weighted margins do not match the targets\n")
	}
	return b.String(), ok, nil
}

// Shares prints the weighted share at each level of a variable with a confidence
// interval built on the effective sample size, which is the only honest width for
// a weighted survey.
func Shares(f *frame.Frame, variable string, weights []float64, summary weight.Summary) (string, error) {
	if !f.Has(variable) {
		return "", fmt.Errorf("%s is not a variable in %s", variable, f.Name)
	}
	totals, err := f.Totals(variable, weights)
	if err != nil {
		return "", err
	}
	base := 0.0
	for _, w := range weights {
		base += w
	}
	if base <= 0 {
		return "", fmt.Errorf("the weights add up to %g", base)
	}
	z, err := stat.ZFor(Confidence)
	if err != nil {
		return "", err
	}
	counts := f.Counts(variable)
	var b strings.Builder
	fmt.Fprintf(&b, "shares of %s at %.0f%% confidence on %.1f effective interviews\n",
		variable, 100*Confidence, summary.Neff)
	fmt.Fprintf(&b, "%-14s %8s %9s %9s %9s\n", "category", "cases", "share %", "+/- %", "unwtd %")
	for i, level := range f.Levels(variable) {
		share := totals[i] / base
		moe, err := weight.MarginOfError(summary.Neff, share, z)
		if err != nil {
			return "", err
		}
		unweighted := 100 * float64(counts[i]) / float64(f.Rows())
		fmt.Fprintf(&b, "%-14s %8d %9.2f %9.2f %9.2f\n",
			level, counts[i], 100*share, 100*moe, unweighted)
	}
	return b.String(), nil
}

// Crosstab prints a crosstabulation.
func Crosstab(t *crosstab.Table) string { return t.Render() }
