package dataset

import (
	"strings"
	"testing"
)

func TestEveryDatasetReadsBack(t *testing.T) {
	names := Names()
	if got := strings.Join(names, ","); got != "omnibus,omnibus-badtargets,sparse" {
		t.Fatalf("datasets=%q", got)
	}
	for _, name := range names {
		f, set, err := Load(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f.Rows() == 0 {
			t.Fatalf("%s holds no respondents", name)
		}
		if set.Count() == 0 {
			t.Fatalf("%s has no margins", name)
		}
		for _, variable := range set.Variables() {
			if !f.Has(variable) {
				t.Fatalf("%s: the margins name %s, which the data does not have", name, variable)
			}
			if missing := f.Missing(variable); missing > 0 {
				t.Fatalf("%s: %s has %d respondents with no answer", name, variable, missing)
			}
		}
	}
}

func TestTheOmnibusIsReadyToWeight(t *testing.T) {
	f, set, err := Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if f.Rows() != 800 {
		t.Fatalf("rows=%d, want 800", f.Rows())
	}
	if got := strings.Join(f.Variables(), ","); got != "region,age,sex,brand" {
		t.Fatalf("variables=%q", got)
	}
	if got := strings.Join(f.Levels("region"), ","); got != "north,south,east,west" {
		t.Fatalf("region levels=%q", got)
	}
	if got := strings.Join(f.Levels("brand"), ","); got != "alpha,beta,gamma" {
		t.Fatalf("brand levels=%q", got)
	}
	for variable, want := range map[string][]int{
		"region": {280, 180, 196, 144},
		"age":    {319, 292, 189},
		"sex":    {463, 337},
		"brand":  {320, 280, 200},
	} {
		got := f.Counts(variable)
		if len(got) != len(want) {
			t.Fatalf("%s has %d levels, want %d", variable, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s counts=%v, want %v", variable, got, want)
			}
		}
	}
	if err := set.Validate(f); err != nil {
		t.Fatalf("the omnibus margins do not fit its data: %v", err)
	}
	if got := strings.Join(set.Variables(), ","); got != "region,age,sex" {
		t.Fatalf("margin variables=%q", got)
	}
	// brand is deliberately not a weighting variable: it is what the survey is
	// about, and there is no population figure for it.
	if set.Has("brand") || set.Of("brand") != nil {
		t.Fatalf("brand should have no margin")
	}
}

// TestTheWorksheetMarginsAreRefused covers the copy of the omnibus margins whose
// regional shares were taken off a worksheet and add up to nine tenths of the
// population. It carries the same data as the omnibus, so nothing but the margins
// can be blamed.
func TestTheWorksheetMarginsAreRefused(t *testing.T) {
	good, _, err := Load("omnibus")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	f, set, err := Load("omnibus-badtargets")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if f.Rows() != good.Rows() {
		t.Fatalf("%d rows against the omnibus %d", f.Rows(), good.Rows())
	}
	region := set.Of("region")
	if region == nil {
		t.Fatalf("there is no regional margin")
	}
	if got := region.Sum(); got < 0.89 || got > 0.91 {
		t.Fatalf("the regional shares add up to %g, want about 0.9", got)
	}
	err = set.Validate(f)
	if err == nil {
		t.Fatalf("margins covering nine tenths of the population were accepted")
	}
	for _, want := range []string{"region", "0.900000", "not 1", "whole population"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("%v, want it to mention %q", err, want)
		}
	}
	// The other two margins in the same file are fine, so the complaint is about
	// the one that is wrong.
	if got := set.Of("age").Sum(); got < 0.999 || got > 1.001 {
		t.Fatalf("the age shares add up to %g", got)
	}
	if got := set.Of("sex").Sum(); got < 0.999 || got > 1.001 {
		t.Fatalf("the sex shares add up to %g", got)
	}
}

func TestTheSparsePilotIsThin(t *testing.T) {
	f, set, err := Load("sparse")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if f.Rows() != 40 {
		t.Fatalf("rows=%d, want 40", f.Rows())
	}
	if err := set.Validate(f); err != nil {
		t.Fatalf("the pilot margins do not fit its data: %v", err)
	}
	if got := strings.Join(f.Levels("region"), ","); got != "north,south,east" {
		t.Fatalf("region levels=%q", got)
	}
	if got := strings.Join(f.Levels("age"), ","); got != "18-34,35+" {
		t.Fatalf("age levels=%q", got)
	}
}

func TestUnknownDatasetsAreNamedInTheComplaint(t *testing.T) {
	if Of("nothing") != nil {
		t.Fatalf("a dataset that is not there came back as something")
	}
	if Of("  OMNIBUS  ") == nil {
		t.Fatalf("the name should be read without regard to case or space")
	}
	_, _, err := Load("nothing")
	if err == nil {
		t.Fatalf("an unknown dataset was loaded")
	}
	for _, want := range []string{"nothing", "omnibus", "sparse"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("%v, want it to mention %q", err, want)
		}
	}
}

func TestCatalogueDescribesEachDataset(t *testing.T) {
	text := Catalogue()
	for _, name := range Names() {
		if !strings.Contains(text, name) {
			t.Fatalf("the catalogue does not list %s:\n%s", name, text)
		}
		if !strings.Contains(text, Of(name).About) {
			t.Fatalf("the catalogue does not say what %s is for:\n%s", name, text)
		}
	}
}
