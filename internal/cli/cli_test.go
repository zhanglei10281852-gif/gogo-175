package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (string, string, int) {
	var out, errs bytes.Buffer
	code := Run(args, &out, &errs)
	return out.String(), errs.String(), code
}

func TestDatasetsCommand(t *testing.T) {
	out, _, code := run("datasets")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"omnibus", "omnibus-badtargets", "sparse"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the list says nothing about %q:\n%s", want, out)
		}
	}
	if _, _, code := run("datasets", "extra"); code != ExitUsage {
		t.Fatalf("an argument to datasets gave exit %d", code)
	}
}

func TestSurveyCommand(t *testing.T) {
	out, _, code := run("survey", "-dataset", "omnibus")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{"National omnibus", "cases     800 respondents", "codebook"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the survey says nothing about %q:\n%s", want, out)
		}
	}
}

func TestTargetsCommand(t *testing.T) {
	out, _, code := run("targets", "-dataset", "omnibus")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{"Census mid-year estimates", "target %", "sample %",
		"the margins can be used on this data"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the target report says nothing about %q:\n%s", want, out)
		}
	}
}

// TestTargetsRefusesMarginsThatDoNotCoverThePopulation covers the worksheet copy
// of the omnibus margins. The regional shares in it add up to nine tenths, so the
// sample cannot be weighted to them, and the command has to say so before any
// weighting is attempted.
func TestTargetsRefusesMarginsThatDoNotCoverThePopulation(t *testing.T) {
	out, _, code := run("targets", "-dataset", "omnibus-badtargets")
	if code != ExitProblem {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{"add up to 0.900000", "not 1", "whole population"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the complaint says nothing about %q:\n%s", want, out)
		}
	}
	// The same command on the good margins is happy.
	if _, _, code := run("targets", "-dataset", "omnibus"); code != ExitOK {
		t.Fatalf("the good margins gave exit %d", code)
	}
	// So is rake, which refuses before it rakes.
	out, _, code = run("rake", "-dataset", "omnibus-badtargets")
	if code != ExitProblem {
		t.Fatalf("rake on the worksheet margins gave exit %d: %s", code, out)
	}
	if !strings.Contains(out, "add up to 0.900000") {
		t.Fatalf("rake did not blame the margins:\n%s", out)
	}
	if strings.Contains(out, "did not settle") {
		t.Fatalf("rake blamed the raking instead of the margins:\n%s", out)
	}
}

func TestRakeCommand(t *testing.T) {
	out, _, code := run("rake", "-dataset", "omnibus", "-shares", "brand")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"margins   region, age, sex",
		"settled after",
		"base      800.0000",
		"deff",
		"neff",
		"achieved margins",
		"every margin landed",
		"shares of brand",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the rake report says nothing about %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "MISSED") {
		t.Fatalf("a settled run missed a margin:\n%s", out)
	}
	if strings.Contains(out, "trim") {
		t.Fatalf("no cap was asked for but the weights were trimmed:\n%s", out)
	}
}

// TestRakeWithACapHoldsTheWeightedBase covers trimming from the command line. A
// cap pulls the largest weights down, which moves the margins a little; what it
// must not do is leave the sample standing for a smaller population than the one
// it was weighted to.
func TestRakeWithACapHoldsTheWeightedBase(t *testing.T) {
	out, _, code := run("rake", "-dataset", "omnibus", "-cap", "1.5")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"trim      capped 55 of 800 weights at 1.5000 mean weights",
		"trim      base 800.0000 before, 800.0000 after",
		"base      800.0000 weighted",
		"weights   min",
		"every margin landed",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the trimmed run says nothing about %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "WARNING") {
		t.Fatalf("the trim warned about the base:\n%s", out)
	}
	if strings.Contains(out, "max 1.6546") {
		t.Fatalf("the cap did not bite:\n%s", out)
	}
	if !strings.Contains(out, "max 1.5000") {
		t.Fatalf("the largest weight is not at the cap:\n%s", out)
	}
	// A cap that nothing reaches leaves the run exactly as it was.
	loose, _, code := run("rake", "-dataset", "omnibus", "-cap", "5")
	if code != ExitOK {
		t.Fatalf("a cap of five gave exit %d: %s", code, loose)
	}
	if !strings.Contains(loose, "trim      capped 0 of 800 weights") {
		t.Fatalf("a cap of five capped something:\n%s", loose)
	}
	if !strings.Contains(loose, "max 1.6546") {
		t.Fatalf("a cap of five moved the largest weight:\n%s", loose)
	}
	if _, _, code := run("rake", "-dataset", "omnibus", "-cap", "0.5"); code != ExitProblem {
		t.Fatalf("a cap below one mean weight gave exit %d", code)
	}
}

func TestCrosstabCommand(t *testing.T) {
	out, _, code := run("crosstab", "-dataset", "omnibus", "-row", "region", "-col", "brand")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"crosstab  region by brand",
		"column %",
		"interviews (unweighted)",
		"chi2      17.3057 on 6 degrees of freedom",
		"cramer v  0.1040",
		"target",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the crosstab says nothing about %q:\n%s", want, out)
		}
	}
	// Weighted, the regional row totals are the population shares.
	if !strings.Contains(out, "31.00") || !strings.Contains(out, "27.00") {
		t.Fatalf("the weighted regional shares are not the targets:\n%s", out)
	}

	// Unweighted, the same table is the raw counts and no raking is done.
	bare, _, code := run("crosstab", "-dataset", "omnibus", "-row", "region", "-col", "brand", "-unweighted")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, bare)
	}
	if !strings.Contains(bare, "chi2      17.3057") {
		t.Fatalf("the test moved with the weights:\n%s", bare)
	}
	if bare == out {
		t.Fatalf("weighting made no difference to the figures")
	}
}

func TestCheckCommand(t *testing.T) {
	out, _, code := run("check", "-dataset", "omnibus")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"survey    National omnibus",
		"codebook",
		"margins   Census mid-year estimates",
		"settled after",
		"achieved margins",
		"every margin landed",
		"crosstab  region by age",
		"shares of region",
		"verdict   the sample is weighted to its margins",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the check says nothing about %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "MISSED") {
		t.Fatalf("the check found a missed margin:\n%s", out)
	}
	// The order of the report follows the order of the work.
	survey := strings.Index(out, "survey    National omnibus")
	margins := strings.Index(out, "margins   Census mid-year estimates")
	achieved := strings.Index(out, "achieved margins")
	verdict := strings.Index(out, "verdict")
	if !(survey < margins && margins < achieved && achieved < verdict) {
		t.Fatalf("the sections are out of order: %d %d %d %d", survey, margins, achieved, verdict)
	}

	// The pilot is thin but sound, so it passes too and is flagged as thin.
	pilot, _, code := run("check", "-dataset", "sparse")
	if code != ExitOK {
		t.Fatalf("the pilot gave exit %d: %s", code, pilot)
	}
	if !strings.Contains(pilot, "note      the smallest expected count") {
		t.Fatalf("the pilot was not flagged as thin:\n%s", pilot)
	}
}

func TestCommandsReadFilesToo(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "pilot.dat")
	margins := filepath.Join(dir, "pilot.margins")
	if err := os.WriteFile(data, []byte(
		"# name: Hand pilot\n# count: n\nregion sex n\nnorth female 30\nnorth male 20\nsouth female 25\nsouth male 25\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(margins, []byte(
		"# name: Hand frame\nregion north 0.4\nregion south 0.6\nsex female 0.5\nsex male 0.5\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	out, _, code := run("survey", "-file", data)
	if code != ExitOK || !strings.Contains(out, "Hand pilot") {
		t.Fatalf("exit %d: %s", code, out)
	}
	out, _, code = run("rake", "-file", data, "-margins", margins)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "every margin landed") {
		t.Fatalf("the hand-written margins were not reached:\n%s", out)
	}
	out, _, code = run("crosstab", "-file", data, "-row", "region", "-col", "sex", "-unweighted")
	if code != ExitOK || !strings.Contains(out, "crosstab  region by sex") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if strings.Contains(out, "target") {
		t.Fatalf("a file read without margins printed a target column:\n%s", out)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"nothing at all", nil},
		{"an unknown command", []string{"weight"}},
		{"an unknown option", []string{"survey", "-datset", "omnibus"}},
		{"a stray argument", []string{"survey", "omnibus"}},
		{"no source", []string{"survey"}},
		{"an unknown dataset", []string{"survey", "-dataset", "nothing"}},
		{"both sources", []string{"survey", "-dataset", "omnibus", "-file", "pilot.dat"}},
		{"a file that is not there", []string{"survey", "-file", "no-such-file.dat"}},
		{"margins with no data", []string{"survey", "-margins", "some.margins"}},
		{"no margins to rake to", []string{"rake", "-file", "no-such-file.dat"}},
		{"a crosstab with no row", []string{"crosstab", "-dataset", "omnibus", "-col", "brand"}},
		{"a crosstab with no column", []string{"crosstab", "-dataset", "omnibus", "-row", "brand"}},
		{"a crosstab on a variable that is not there",
			[]string{"crosstab", "-dataset", "omnibus", "-row", "region", "-col", "colour"}},
		{"shares of a variable that is not there",
			[]string{"rake", "-dataset", "omnibus", "-shares", "colour"}},
	}
	for _, c := range cases {
		out, errs, code := run(c.args...)
		if code != ExitUsage {
			t.Errorf("%s: exit %d\nout: %s\nerr: %s", c.name, code, out, errs)
		}
	}
	out, _, code := run("help")
	if code != ExitOK || !strings.Contains(out, "survey weighting") {
		t.Fatalf("help gave exit %d: %s", code, out)
	}
	for _, flag := range []string{"-h", "-help", "--help"} {
		if _, _, code := run(flag); code != ExitOK {
			t.Errorf("%s gave exit %d", flag, code)
		}
	}
}
