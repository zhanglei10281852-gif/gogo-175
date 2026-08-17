// Package crosstab cross-tabulates two survey variables.
//
// The table carries both the weighted figures, which are what gets quoted, and
// the unweighted counts, which are what the reader needs in order to know how
// much of the survey is behind each cell. The chi-square test is computed on the
// counts: a test on weighted figures pretends the weighted base is a number of
// interviews, which it is not, and would call differences significant on the
// strength of a handful of heavily weighted respondents.
//
// A row variable that the sample was weighted on has a population share to be
// held against, and printing it next to the weighted share is the cheapest check
// there is that the weighting did what it claimed. Most variables are not
// weighting variables, so most tables have no such column.
package crosstab

import (
	"fmt"
	"math"
	"strings"

	"rimweight/internal/frame"
	"rimweight/internal/margin"
	"rimweight/internal/stat"
)

// SmallExpected is the smallest expected count a chi-square test is comfortable
// with. Below it the test is on thin ice and the table says so.
const SmallExpected = 5.0

// Table is one crosstabulation.
type Table struct {
	Row string
	Col string

	RowLevels []string
	ColLevels []string

	// Weighted is the weighted figure in each cell, rows outermost.
	Weighted [][]float64
	// Counts is the number of interviews in each cell.
	Counts [][]int

	RowTotals []float64
	ColTotals []float64
	RowCounts []int
	ColCounts []int

	// Base is the weighted total and N is the number of interviews.
	Base float64
	N    int

	ChiSquare   float64
	DF          int
	P           float64
	CramersV    float64
	MinExpected float64

	// Targets is the population share of each row level, when the sample was
	// weighted on the row variable. HasTargets says whether it was.
	Targets    []float64
	HasTargets bool
}

// Build cross-tabulates two variables using the weights supplied. The margin set
// may be nil, and may perfectly well carry no margin for the row variable.
func Build(f *frame.Frame, weights []float64, row, col string, set *margin.Set) (*Table, error) {
	if !f.Has(row) {
		return nil, fmt.Errorf("%s is not a variable in %s", row, f.Name)
	}
	if !f.Has(col) {
		return nil, fmt.Errorf("%s is not a variable in %s", col, f.Name)
	}
	if row == col {
		return nil, fmt.Errorf("%s cannot be crossed with itself", row)
	}
	if len(weights) != f.Rows() {
		return nil, fmt.Errorf("%d weights for %d respondents", len(weights), f.Rows())
	}

	t := &Table{
		Row:       row,
		Col:       col,
		RowLevels: f.Levels(row),
		ColLevels: f.Levels(col),
	}
	t.Weighted = make([][]float64, len(t.RowLevels))
	t.Counts = make([][]int, len(t.RowLevels))
	for i := range t.RowLevels {
		t.Weighted[i] = make([]float64, len(t.ColLevels))
		t.Counts[i] = make([]int, len(t.ColLevels))
	}
	t.RowTotals = make([]float64, len(t.RowLevels))
	t.ColTotals = make([]float64, len(t.ColLevels))
	t.RowCounts = make([]int, len(t.RowLevels))
	t.ColCounts = make([]int, len(t.ColLevels))

	for r := 0; r < f.Rows(); r++ {
		i, j := f.Code(row, r), f.Code(col, r)
		if i < 0 || j < 0 {
			continue
		}
		w := weights[r]
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil, fmt.Errorf("the weight of respondent %d is %g", r+1, w)
		}
		t.Weighted[i][j] += w
		t.Counts[i][j]++
		t.RowTotals[i] += w
		t.ColTotals[j] += w
		t.RowCounts[i]++
		t.ColCounts[j]++
		t.Base += w
		t.N++
	}
	if t.N == 0 {
		return nil, fmt.Errorf("no respondent has an answer on both %s and %s", row, col)
	}

	if err := t.test(); err != nil {
		return nil, err
	}

	if set != nil {
		if target := set.Of(row); target != nil {
			t.Targets = make([]float64, len(t.RowLevels))
			for i, level := range t.RowLevels {
				share, ok := target.Share(level)
				if !ok {
					share = math.NaN()
				}
				t.Targets[i] = share
			}
			t.HasTargets = true
		}
	}
	return t, nil
}

// test computes the chi-square statistic on the counts and its tail probability.
func (t *Table) test() error {
	t.MinExpected = math.Inf(1)
	t.ChiSquare = 0
	rows, cols := 0, 0
	for _, n := range t.RowCounts {
		if n > 0 {
			rows++
		}
	}
	for _, n := range t.ColCounts {
		if n > 0 {
			cols++
		}
	}
	for i := range t.RowLevels {
		if t.RowCounts[i] == 0 {
			continue
		}
		for j := range t.ColLevels {
			if t.ColCounts[j] == 0 {
				continue
			}
			expected := float64(t.RowCounts[i]) * float64(t.ColCounts[j]) / float64(t.N)
			t.MinExpected = math.Min(t.MinExpected, expected)
			diff := float64(t.Counts[i][j]) - expected
			t.ChiSquare += diff * diff / expected
		}
	}
	t.DF = (rows - 1) * (cols - 1)
	if t.DF < 1 {
		t.P = math.NaN()
		t.CramersV = math.NaN()
		return nil
	}
	smaller := rows
	if cols < smaller {
		smaller = cols
	}
	t.CramersV = math.Sqrt(t.ChiSquare / (float64(t.N) * float64(smaller-1)))
	p, err := stat.ChiSquareUpperTail(t.ChiSquare, t.DF)
	if err != nil {
		return fmt.Errorf("%s by %s: %v", t.Row, t.Col, err)
	}
	t.P = p
	return nil
}

// ColumnPercent is the weighted share of a column that falls in a row, which is
// how a crosstab is normally read.
func (t *Table) ColumnPercent(i, j int) float64 {
	if t.ColTotals[j] == 0 {
		return math.NaN()
	}
	return 100 * t.Weighted[i][j] / t.ColTotals[j]
}

// RowPercent is the weighted share of a row that falls in a column.
func (t *Table) RowPercent(i, j int) float64 {
	if t.RowTotals[i] == 0 {
		return math.NaN()
	}
	return 100 * t.Weighted[i][j] / t.RowTotals[i]
}

// Strength puts Cramer's V in words. It says how far apart the columns are, which
// is a different question from whether the sample is big enough to be sure of it.
func (t *Table) Strength() string {
	switch {
	case math.IsNaN(t.CramersV):
		return "(the table has only one row or column, so there is nothing to compare)"
	case t.CramersV < 0.05:
		return "(the columns are all but identical)"
	case t.CramersV < 0.10:
		return "(the columns differ a little)"
	case t.CramersV < 0.20:
		return "(the columns differ moderately)"
	case t.CramersV < 0.35:
		return "(the columns differ a good deal)"
	default:
		return "(the columns are quite different)"
	}
}

// Warnings lists what a reader should be told about the table before reading it.
func (t *Table) Warnings() []string {
	var out []string
	if t.MinExpected < SmallExpected && !math.IsInf(t.MinExpected, 1) {
		out = append(out, fmt.Sprintf(
			"the smallest expected count is %.2f, below %.0f: read the tail probability as an indication only",
			t.MinExpected, SmallExpected))
	}
	for i := range t.RowLevels {
		if t.RowCounts[i] == 0 {
			out = append(out, fmt.Sprintf("no interview falls at %s=%s", t.Row, t.RowLevels[i]))
		} else if t.RowCounts[i] < 30 {
			out = append(out, fmt.Sprintf("%s=%s rests on %d interviews",
				t.Row, t.RowLevels[i], t.RowCounts[i]))
		}
	}
	for j := range t.ColLevels {
		if t.ColCounts[j] == 0 {
			out = append(out, fmt.Sprintf("no interview falls at %s=%s", t.Col, t.ColLevels[j]))
		} else if t.ColCounts[j] < 30 {
			out = append(out, fmt.Sprintf("%s=%s rests on %d interviews",
				t.Col, t.ColLevels[j], t.ColCounts[j]))
		}
	}
	return out
}

// Render prints the table: weighted column percentages, the unweighted counts
// behind them, and the test.
func (t *Table) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "crosstab  %s by %s\n", t.Row, t.Col)
	fmt.Fprintf(&b, "base      %.2f weighted, %d interviews\n", t.Base, t.N)

	width := len(t.Row)
	for _, level := range t.RowLevels {
		if len(level) > width {
			width = len(level)
		}
	}
	if width < 12 {
		width = 12
	}

	fmt.Fprintf(&b, "\ncolumn %% (weighted)\n")
	fmt.Fprintf(&b, "%-*s", width, t.Row)
	for _, level := range t.ColLevels {
		fmt.Fprintf(&b, " %9s", level)
	}
	fmt.Fprintf(&b, " %9s", "all")
	if t.HasTargets {
		fmt.Fprintf(&b, " %9s", "target")
	}
	fmt.Fprintf(&b, "\n")
	for i, level := range t.RowLevels {
		fmt.Fprintf(&b, "%-*s", width, level)
		for j := range t.ColLevels {
			fmt.Fprintf(&b, " %9.2f", t.ColumnPercent(i, j))
		}
		fmt.Fprintf(&b, " %9.2f", 100*t.RowTotals[i]/t.Base)
		if t.HasTargets {
			fmt.Fprintf(&b, " %9.2f", 100*t.Targets[i])
		}
		fmt.Fprintf(&b, "\n")
	}
	fmt.Fprintf(&b, "%-*s", width, "total")
	for range t.ColLevels {
		fmt.Fprintf(&b, " %9.2f", 100.0)
	}
	fmt.Fprintf(&b, " %9.2f", 100.0)
	if t.HasTargets {
		fmt.Fprintf(&b, " %9.2f", 100.0)
	}
	fmt.Fprintf(&b, "\n")

	fmt.Fprintf(&b, "\ninterviews (unweighted)\n")
	fmt.Fprintf(&b, "%-*s", width, t.Row)
	for _, level := range t.ColLevels {
		fmt.Fprintf(&b, " %9s", level)
	}
	fmt.Fprintf(&b, " %9s\n", "all")
	for i, level := range t.RowLevels {
		fmt.Fprintf(&b, "%-*s", width, level)
		for j := range t.ColLevels {
			fmt.Fprintf(&b, " %9d", t.Counts[i][j])
		}
		fmt.Fprintf(&b, " %9d\n", t.RowCounts[i])
	}
	fmt.Fprintf(&b, "%-*s", width, "total")
	for j := range t.ColLevels {
		fmt.Fprintf(&b, " %9d", t.ColCounts[j])
	}
	fmt.Fprintf(&b, " %9d\n", t.N)

	fmt.Fprintf(&b, "\nchi2      %.4f on %d degrees of freedom\n", t.ChiSquare, t.DF)
	if math.IsNaN(t.P) {
		fmt.Fprintf(&b, "p         (no test: the table has only one row or column)\n")
	} else {
		fmt.Fprintf(&b, "p         %.4f %s\n", t.P, stat.Verdict(t.P))
	}
	fmt.Fprintf(&b, "cramer v  %.4f %s\n", t.CramersV, t.Strength())
	for _, warning := range t.Warnings() {
		fmt.Fprintf(&b, "note      %s\n", warning)
	}
	return b.String()
}
