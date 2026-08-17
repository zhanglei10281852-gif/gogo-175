package crosstab

import (
	"math"
	"strings"
	"testing"

	"rimweight/internal/dataset"
	"rimweight/internal/frame"
	"rimweight/internal/margin"
	"rimweight/internal/rake"
)

func omnibus(t *testing.T) (*frame.Frame, *margin.Set) {
	t.Helper()
	f, set, err := dataset.Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return f, set
}

func TestBuildCountsTheCellsAndTestsThem(t *testing.T) {
	f, _ := omnibus(t)
	table, err := Build(f, f.DesignWeights(), "brand", "region", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if table.Row != "brand" || table.Col != "region" {
		t.Fatalf("row=%q col=%q", table.Row, table.Col)
	}
	if got := strings.Join(table.RowLevels, ","); got != "alpha,beta,gamma" {
		t.Fatalf("row levels=%q", got)
	}
	if got := strings.Join(table.ColLevels, ","); got != "north,south,east,west" {
		t.Fatalf("col levels=%q", got)
	}
	want := [][]int{
		{124, 66, 82, 48},
		{88, 72, 76, 44},
		{68, 42, 38, 52},
	}
	for i := range want {
		for j := range want[i] {
			if table.Counts[i][j] != want[i][j] {
				t.Fatalf("cell %s by %s holds %d interviews, want %d",
					table.RowLevels[i], table.ColLevels[j], table.Counts[i][j], want[i][j])
			}
		}
	}
	if table.N != 800 || math.Abs(table.Base-800) > 1e-12 {
		t.Fatalf("n=%d base=%g", table.N, table.Base)
	}
	for i, total := range []int{320, 280, 200} {
		if table.RowCounts[i] != total {
			t.Fatalf("%s totals %d, want %d", table.RowLevels[i], table.RowCounts[i], total)
		}
	}
	for j, total := range []int{280, 180, 196, 144} {
		if table.ColCounts[j] != total {
			t.Fatalf("%s totals %d, want %d", table.ColLevels[j], table.ColCounts[j], total)
		}
	}
	if table.DF != 6 {
		t.Fatalf("df=%d, want 6", table.DF)
	}
	if math.Abs(table.ChiSquare-17.305734) > 1e-5 {
		t.Fatalf("chi2=%.6f, want 17.305734", table.ChiSquare)
	}
	if math.Abs(table.CramersV-0.104) > 1e-5 {
		t.Fatalf("cramer v=%.6f, want 0.104000", table.CramersV)
	}
	if math.Abs(table.MinExpected-36) > 1e-9 {
		t.Fatalf("smallest expected count=%g, want 36", table.MinExpected)
	}
	if table.P < 0 || table.P > 1 {
		t.Fatalf("p=%g is not a probability", table.P)
	}
	if len(table.Warnings()) != 0 {
		t.Fatalf("a table of 800 interviews was flagged: %v", table.Warnings())
	}
	if table.HasTargets {
		t.Fatalf("a table built without margins reported targets")
	}
	if !strings.Contains(table.Strength(), "differ") {
		t.Fatalf("strength=%q", table.Strength())
	}
	rendered := table.Render()
	for _, want := range []string{
		"crosstab  brand by region", "800 interviews", "column %", "interviews (unweighted)",
		"chi2      17.3057 on 6 degrees of freedom", "cramer v  0.1040", "alpha", "gamma",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the rendering says nothing about %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "target") {
		t.Fatalf("a table with no margins printed a target column:\n%s", rendered)
	}
}

func TestPercentagesAddUp(t *testing.T) {
	f, _ := omnibus(t)
	table, err := Build(f, f.DesignWeights(), "brand", "region", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for j := range table.ColLevels {
		total := 0.0
		for i := range table.RowLevels {
			total += table.ColumnPercent(i, j)
		}
		if math.Abs(total-100) > 1e-9 {
			t.Fatalf("the %s column adds up to %.9f%%", table.ColLevels[j], total)
		}
	}
	for i := range table.RowLevels {
		total := 0.0
		for j := range table.ColLevels {
			total += table.RowPercent(i, j)
		}
		if math.Abs(total-100) > 1e-9 {
			t.Fatalf("the %s row adds up to %.9f%%", table.RowLevels[i], total)
		}
	}
	// With every respondent weighted alike the weighted table is the count table.
	if got := table.ColumnPercent(0, 0); math.Abs(got-100*124.0/280.0) > 1e-9 {
		t.Fatalf("alpha in the north is %.6f%%, want %.6f%%", got, 100*124.0/280.0)
	}
}

func TestWeightingMovesTheFiguresButNotTheCounts(t *testing.T) {
	f, set := omnibus(t)
	result, err := rake.Run(f, set)
	if err != nil {
		t.Fatalf("rake: %v", err)
	}
	weighted, err := Build(f, result.Weights, "brand", "region", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	unweighted, err := Build(f, f.DesignWeights(), "brand", "region", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if weighted.N != unweighted.N {
		t.Fatalf("%d interviews weighted against %d unweighted", weighted.N, unweighted.N)
	}
	if math.Abs(weighted.ChiSquare-unweighted.ChiSquare) > 1e-12 {
		t.Fatalf("the test moved with the weights: %g against %g",
			weighted.ChiSquare, unweighted.ChiSquare)
	}
	for i := range weighted.RowLevels {
		for j := range weighted.ColLevels {
			if weighted.Counts[i][j] != unweighted.Counts[i][j] {
				t.Fatalf("the interview count in cell %d,%d moved with the weights", i, j)
			}
		}
	}
	// The weighted regional totals are the population shares the sample was
	// raked to, which the unweighted ones are not.
	for j, share := range []float64{0.31, 0.24, 0.27, 0.18} {
		if got := weighted.ColTotals[j] / weighted.Base; math.Abs(got-share) > 1e-6 {
			t.Fatalf("%s came out at %.6f, want %.6f", weighted.ColLevels[j], got, share)
		}
	}
	if math.Abs(unweighted.ColTotals[0]/unweighted.Base-0.31) < 0.01 {
		t.Fatalf("the unweighted sample was already on its margins")
	}
}

// TestTheTargetColumnFollowsTheRowVariable covers the population share printed
// against each row. A row variable the sample was weighted on has one; a row
// variable it was not weighted on has none, which is the ordinary case.
func TestTheTargetColumnFollowsTheRowVariable(t *testing.T) {
	f, set := omnibus(t)
	weights := f.DesignWeights()

	// region is a weighting variable, so its targets are known.
	table, err := Build(f, weights, "region", "brand", set)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !table.HasTargets {
		t.Fatalf("region is a weighting variable and should carry targets")
	}
	for i, share := range []float64{0.31, 0.24, 0.27, 0.18} {
		if math.Abs(table.Targets[i]-share) > 1e-12 {
			t.Fatalf("the target for %s is %g, want %g", table.RowLevels[i], table.Targets[i], share)
		}
	}
	if !strings.Contains(table.Render(), "target") {
		t.Fatalf("the target column is missing:\n%s", table.Render())
	}

	// Handed no margins at all, the same table has no target column.
	bare, err := Build(f, weights, "region", "brand", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if bare.HasTargets || bare.Targets != nil {
		t.Fatalf("a table built without margins carries targets")
	}
	if strings.Contains(bare.Render(), "target") {
		t.Fatalf("a table built without margins printed a target column")
	}
	// Everything else about the two tables is the same.
	if bare.ChiSquare != table.ChiSquare || bare.N != table.N {
		t.Fatalf("the margins changed the table itself")
	}
}

func TestThinTablesAreFlagged(t *testing.T) {
	f, set, err := dataset.Load("sparse")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	table, err := Build(f, f.DesignWeights(), "region", "brand", set)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if table.N != 40 {
		t.Fatalf("n=%d, want 40", table.N)
	}
	if table.DF != 4 {
		t.Fatalf("df=%d, want 4", table.DF)
	}
	if math.Abs(table.ChiSquare-5.115648) > 1e-5 {
		t.Fatalf("chi2=%.6f, want 5.115648", table.ChiSquare)
	}
	if math.Abs(table.MinExpected-3.6) > 1e-9 {
		t.Fatalf("smallest expected count=%g, want 3.6", table.MinExpected)
	}
	warnings := table.Warnings()
	if len(warnings) == 0 {
		t.Fatalf("a table with an expected count of 3.6 was not flagged")
	}
	if !strings.Contains(warnings[0], "smallest expected count is 3.60") {
		t.Fatalf("the first note reads %q", warnings[0])
	}
	joined := strings.Join(warnings, "\n")
	for _, want := range []string{"region=north rests on 13 interviews", "brand=beta rests on 12 interviews"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the notes say nothing about %q:\n%s", want, joined)
		}
	}
	if !strings.Contains(table.Render(), "note      the smallest expected count") {
		t.Fatalf("the notes are missing from the rendering:\n%s", table.Render())
	}
}

func TestATableWithOneRowHasNothingToTest(t *testing.T) {
	f, err := frame.ParseString("flat.dat",
		"# count: n\nregion brand n\nnorth alpha 10\nnorth beta 12\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	table, err := Build(f, f.DesignWeights(), "region", "brand", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if table.DF != 0 {
		t.Fatalf("df=%d, want 0", table.DF)
	}
	if !math.IsNaN(table.P) || !math.IsNaN(table.CramersV) {
		t.Fatalf("p=%g v=%g, want both to be missing", table.P, table.CramersV)
	}
	rendered := table.Render()
	if !strings.Contains(rendered, "no test") {
		t.Fatalf("the rendering claims a test:\n%s", rendered)
	}
	if !strings.Contains(table.Strength(), "nothing to compare") {
		t.Fatalf("strength=%q", table.Strength())
	}
}

func TestBuildRefusesWhatItCannotTabulate(t *testing.T) {
	f, _ := omnibus(t)
	weights := f.DesignWeights()
	cases := []struct {
		name     string
		row, col string
		weights  []float64
		want     string
	}{
		{"row not a variable", "colour", "region", weights, "colour is not a variable"},
		{"col not a variable", "region", "colour", weights, "colour is not a variable"},
		{"crossed with itself", "region", "region", weights, "cannot be crossed with itself"},
		{"wrong number of weights", "region", "brand", []float64{1, 2, 3}, "3 weights for 800 respondents"},
	}
	for _, c := range cases {
		_, err := Build(f, c.weights, c.row, c.col, nil)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
	broken := make([]float64, f.Rows())
	for i := range broken {
		broken[i] = 1
	}
	broken[17] = 0
	if _, err := Build(f, broken, "region", "brand", nil); err == nil ||
		!strings.Contains(err.Error(), "respondent 18") {
		t.Errorf("a weight of nought gave %v", err)
	}
}

// TestTailProbabilitiesRankTablesTheSameWayTheStatisticDoes checks that the tail
// probability is read off the table it belongs to: a table with more scatter for
// its size is the less likely one.
func TestTailProbabilitiesRankTablesTheSameWayTheStatisticDoes(t *testing.T) {
	f, _ := omnibus(t)
	strong, err := Build(f, f.DesignWeights(), "brand", "region", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	weak, err := Build(f, f.DesignWeights(), "age", "sex", nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if weak.ChiSquare >= strong.ChiSquare {
		t.Fatalf("age by sex scattered more than brand by region: %g against %g",
			weak.ChiSquare, strong.ChiSquare)
	}
	if weak.P <= strong.P {
		t.Fatalf("the table with less scatter came out less likely: %g against %g", weak.P, strong.P)
	}
	for _, table := range []*Table{strong, weak} {
		if table.P < 0 || table.P > 1 || math.IsNaN(table.P) {
			t.Fatalf("%s by %s gave p=%g", table.Row, table.Col, table.P)
		}
	}
}
