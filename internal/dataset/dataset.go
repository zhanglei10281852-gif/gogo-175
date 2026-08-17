// Package dataset holds the survey tables and population margins that ship
// with the tool.
//
// A weighting run needs two things that rarely arrive together: a respondent
// level table and a set of population margins from outside the survey. Carrying
// a few matched pairs means the whole pipeline can be exercised, and argued
// about, without a data file to hand.
package dataset

import (
	"fmt"
	"sort"
	"strings"

	"rimweight/internal/frame"
	"rimweight/internal/margin"
)

// Dataset is a survey table together with the margins it is meant to be
// weighted to.
type Dataset struct {
	Name    string
	About   string
	Data    string
	Margins string
}

// Of looks a dataset up by name, ignoring case and surrounding space. It answers
// with nothing when there is no such dataset.
func Of(name string) *Dataset {
	return catalogue[strings.ToLower(strings.TrimSpace(name))]
}

// Names lists the datasets in alphabetical order.
func Names() []string {
	out := make([]string, 0, len(catalogue))
	for name := range catalogue {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Load reads a dataset into a frame and a margin set.
func Load(name string) (*frame.Frame, *margin.Set, error) {
	held := Of(name)
	if held == nil {
		return nil, nil, fmt.Errorf("there is no dataset called %q; the datasets are %s",
			name, strings.Join(Names(), ", "))
	}
	f, err := frame.ParseString(held.Name+".dat", held.Data)
	if err != nil {
		return nil, nil, err
	}
	set, err := margin.ParseString(held.Name+".margins", held.Margins)
	if err != nil {
		return nil, nil, err
	}
	return f, set, nil
}

// Catalogue prints what the datasets are for.
func Catalogue() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-20s %s\n", "dataset", "about")
	for _, name := range Names() {
		held := catalogue[name]
		fmt.Fprintf(&b, "%-20s %s\n", name, held.About)
	}
	return b.String()
}

var catalogue = map[string]*Dataset{
	"omnibus": {
		Name:  "omnibus",
		About: "800 interviews with regional, age and sex margins",
		Data: `# name: National omnibus, wave 14
# about: 800 face-to-face interviews collapsed to one line per cell
# count: count
region         age      sex      brand    count
north          18-34    female   alpha       33
north          18-34    male     alpha       22
north          35-54    female   alpha       25
north          35-54    male     alpha       17
north          55+      female   alpha       16
north          55+      male     alpha       11
north          18-34    female   beta        23
north          18-34    male     beta        15
north          35-54    female   beta        18
north          35-54    male     beta        12
north          55+      female   beta        12
north          55+      male     beta         8
north          18-34    female   gamma       18
north          18-34    male     gamma       12
north          35-54    female   gamma       14
north          35-54    male     gamma        9
north          55+      female   gamma        9
north          55+      male     gamma        6
south          18-34    female   alpha       14
south          18-34    male     alpha       11
south          35-54    female   alpha       14
south          35-54    male     alpha       11
south          55+      female   alpha        9
south          55+      male     alpha        7
south          18-34    female   beta        15
south          18-34    male     beta        12
south          35-54    female   beta        15
south          35-54    male     beta        12
south          55+      female   beta        10
south          55+      male     beta         8
south          18-34    female   gamma        9
south          18-34    male     gamma        7
south          35-54    female   gamma        9
south          35-54    male     gamma        7
south          55+      female   gamma        6
south          55+      male     gamma        4
east           18-34    female   alpha       17
east           18-34    male     alpha       13
east           35-54    female   alpha       18
east           35-54    male     alpha       14
east           55+      female   alpha       11
east           55+      male     alpha        9
east           18-34    female   beta        15
east           18-34    male     beta        12
east           35-54    female   beta        17
east           35-54    male     beta        13
east           55+      female   beta        11
east           55+      male     beta         8
east           18-34    female   gamma        8
east           18-34    male     gamma        6
east           35-54    female   gamma        9
east           35-54    male     gamma        6
east           55+      female   gamma        5
east           55+      male     gamma        4
west           18-34    female   alpha       11
west           18-34    male     alpha        8
west           35-54    female   alpha       10
west           35-54    male     alpha        7
west           55+      female   alpha        7
west           55+      male     alpha        5
west           18-34    female   beta        10
west           18-34    male     beta         7
west           35-54    female   beta         9
west           35-54    male     beta         7
west           55+      female   beta         6
west           55+      male     beta         5
west           18-34    female   gamma       12
west           18-34    male     gamma        9
west           35-54    female   gamma       11
west           35-54    male     gamma        8
west           55+      female   gamma        7
west           55+      male     gamma        5
`,
		Margins: `# name: Census mid-year estimates
# about: population shares the omnibus is weighted to
region north 0.31
region south 0.24
region east  0.27
region west  0.18
age 18-34 0.34
age 35-54 0.35
age 55+   0.31
sex female 0.51
sex male   0.49
`,
	},
	"omnibus-badtargets": {
		Name:  "omnibus-badtargets",
		About: "the omnibus with regional shares copied off a worksheet",
		Data: `# name: National omnibus, wave 14
# about: 800 face-to-face interviews collapsed to one line per cell
# count: count
region         age      sex      brand    count
north          18-34    female   alpha       33
north          18-34    male     alpha       22
north          35-54    female   alpha       25
north          35-54    male     alpha       17
north          55+      female   alpha       16
north          55+      male     alpha       11
north          18-34    female   beta        23
north          18-34    male     beta        15
north          35-54    female   beta        18
north          35-54    male     beta        12
north          55+      female   beta        12
north          55+      male     beta         8
north          18-34    female   gamma       18
north          18-34    male     gamma       12
north          35-54    female   gamma       14
north          35-54    male     gamma        9
north          55+      female   gamma        9
north          55+      male     gamma        6
south          18-34    female   alpha       14
south          18-34    male     alpha       11
south          35-54    female   alpha       14
south          35-54    male     alpha       11
south          55+      female   alpha        9
south          55+      male     alpha        7
south          18-34    female   beta        15
south          18-34    male     beta        12
south          35-54    female   beta        15
south          35-54    male     beta        12
south          55+      female   beta        10
south          55+      male     beta         8
south          18-34    female   gamma        9
south          18-34    male     gamma        7
south          35-54    female   gamma        9
south          35-54    male     gamma        7
south          55+      female   gamma        6
south          55+      male     gamma        4
east           18-34    female   alpha       17
east           18-34    male     alpha       13
east           35-54    female   alpha       18
east           35-54    male     alpha       14
east           55+      female   alpha       11
east           55+      male     alpha        9
east           18-34    female   beta        15
east           18-34    male     beta        12
east           35-54    female   beta        17
east           35-54    male     beta        13
east           55+      female   beta        11
east           55+      male     beta         8
east           18-34    female   gamma        8
east           18-34    male     gamma        6
east           35-54    female   gamma        9
east           35-54    male     gamma        6
east           55+      female   gamma        5
east           55+      male     gamma        4
west           18-34    female   alpha       11
west           18-34    male     alpha        8
west           35-54    female   alpha       10
west           35-54    male     alpha        7
west           55+      female   alpha        7
west           55+      male     alpha        5
west           18-34    female   beta        10
west           18-34    male     beta         7
west           35-54    female   beta         9
west           35-54    male     beta         7
west           55+      female   beta         6
west           55+      male     beta         5
west           18-34    female   gamma       12
west           18-34    male     gamma        9
west           35-54    female   gamma       11
west           35-54    male     gamma        8
west           55+      female   gamma        7
west           55+      male     gamma        5
`,
		Margins: `# name: Census mid-year estimates, regional worksheet
# about: the same margins with the regional shares taken from a worksheet
region north 0.28
region south 0.21
region east  0.24
region west  0.17
age 18-34 0.34
age 35-54 0.35
age 55+   0.31
sex female 0.51
sex male   0.49
`,
	},
	"sparse": {
		Name:  "sparse",
		About: "40 interviews from a regional pilot, thin in places",
		Data: `# name: Regional pilot, first field week
# about: 40 interviews from the first week of a regional pilot
# count: count
region         age      sex      brand    count
north          18-34    female   alpha        2
north          18-34    male     alpha        2
north          35+      female   alpha        1
north          35+      male     alpha        1
north          18-34    female   beta         1
north          18-34    male     beta         1
north          35+      female   beta         1
north          35+      male     beta         1
north          18-34    female   gamma        1
north          18-34    male     gamma        1
north          35+      female   gamma        1
south          18-34    female   alpha        2
south          18-34    male     alpha        1
south          35+      female   alpha        1
south          35+      male     alpha        1
south          18-34    female   beta         2
south          18-34    male     beta         1
south          35+      female   beta         1
south          35+      male     beta         1
south          18-34    female   gamma        1
south          18-34    male     gamma        1
east           18-34    female   alpha        1
east           18-34    male     alpha        1
east           35+      female   alpha        1
east           35+      male     alpha        1
east           18-34    female   beta         1
east           18-34    male     beta         1
east           35+      female   beta         1
east           18-34    female   gamma        2
east           18-34    male     gamma        2
east           35+      female   gamma        2
east           35+      male     gamma        2
`,
		Margins: `# name: Regional frame
# about: population shares for the three pilot regions
region north 0.36
region south 0.30
region east  0.34
age 18-34 0.42
age 35+   0.58
sex female 0.51
sex male   0.49
`,
	},
}
