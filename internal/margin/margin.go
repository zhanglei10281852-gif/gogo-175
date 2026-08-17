// Package margin holds the population margins a sample is weighted to.
//
// A margin is a variable together with the share of the population that falls at
// each of its levels. Those shares are the only outside information a weighting
// run has, so they are checked hard before anything is done with them: they must
// name levels the data actually has, they must cover every level the data has,
// they must all be positive, and they must add up to the whole population.
package margin

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"rimweight/internal/frame"
)

// SumTolerance is how far a set of shares may fall from one and still be taken as
// covering the population. It is loose enough for shares quoted to four decimal
// places and tight enough to catch a mistyped digit.
const SumTolerance = 1e-6

// Target is the population margin for one variable.
type Target struct {
	Variable string
	Order    []string
	Shares   map[string]float64
	Lines    map[string]int
}

// Share is the population share at a level.
func (t Target) Share(level string) (float64, bool) {
	share, ok := t.Shares[level]
	return share, ok
}

// Sum is what the shares add up to.
func (t Target) Sum() float64 {
	total := 0.0
	for _, share := range t.Shares {
		total += share
	}
	return total
}

// Levels lists the levels the margin names, in the order it named them.
func (t Target) Levels() []string {
	out := make([]string, len(t.Order))
	copy(out, t.Order)
	return out
}

// Set is a collection of population margins, one per variable.
type Set struct {
	Source string
	Name   string
	About  string

	order   []string
	targets map[string]*Target
}

// Variables lists the variables the set carries margins for, in the order they
// were read, which is the order a weighting run works through them.
func (s *Set) Variables() []string {
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

// Count is how many variables the set carries margins for.
func (s *Set) Count() int { return len(s.order) }

// Of looks a margin up by variable. It answers with nothing when the set carries
// no margin for that variable, which is the ordinary case for any variable the
// sample is not weighted on.
func (s *Set) Of(variable string) *Target {
	return s.targets[variable]
}

// Has reports whether the set carries a margin for a variable.
func (s *Set) Has(variable string) bool { return s.targets[variable] != nil }

// Validate checks the margins against the data they will be used on. Everything
// that could make a weighting run quietly wrong is refused here.
func (s *Set) Validate(f *frame.Frame) error {
	if len(s.order) == 0 {
		return fmt.Errorf("%s: no margins were read", s.Source)
	}
	for _, variable := range s.order {
		target := s.targets[variable]
		if !f.Has(variable) {
			return fmt.Errorf("%s: %s has a margin but is not a variable in %s",
				s.Source, variable, f.Name)
		}
		if missing := f.Missing(variable); missing > 0 {
			return fmt.Errorf("%s: %s has a margin but %d respondents have no answer on it",
				s.Source, variable, missing)
		}
		levels := f.Levels(variable)
		for _, level := range target.Order {
			if f.LevelIndex(variable, level) < 0 {
				return fmt.Errorf("%s line %d: %s has no level %q in %s; the levels are %s",
					s.Source, target.Lines[level], variable, level, f.Name, strings.Join(levels, ", "))
			}
			share := target.Shares[level]
			if math.IsNaN(share) || math.IsInf(share, 0) {
				return fmt.Errorf("%s line %d: the share for %s=%s reads %g, which is not a share",
					s.Source, target.Lines[level], variable, level, share)
			}
			if share <= 0 {
				return fmt.Errorf("%s line %d: the share for %s=%s is %g; a margin share must be positive",
					s.Source, target.Lines[level], variable, level, share)
			}
		}
		for _, level := range levels {
			if _, ok := target.Shares[level]; !ok {
				return fmt.Errorf("%s: the margin for %s does not cover the level %q that %s has",
					s.Source, variable, level, f.Name)
			}
		}
		if sum := target.Sum(); math.Abs(sum-1) > SumTolerance {
			return fmt.Errorf("%s: the shares for %s add up to %.6f, not 1; a margin has to cover the whole population",
				s.Source, variable, sum)
		}
	}
	return nil
}

// Render prints the margins.
func (s *Set) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "margins   %s\n", s.Name)
	if s.About != "" {
		fmt.Fprintf(&b, "about     %s\n", s.About)
	}
	fmt.Fprintf(&b, "%-14s %-14s %10s\n", "variable", "level", "share %")
	for _, variable := range s.order {
		target := s.targets[variable]
		for _, level := range target.Order {
			fmt.Fprintf(&b, "%-14s %-14s %10.2f\n", variable, level, 100*target.Shares[level])
		}
		fmt.Fprintf(&b, "%-14s %-14s %10.2f\n", "", "total", 100*target.Sum())
	}
	return b.String()
}

// SortedVariables lists the variables in alphabetical order, which is how an
// index of a large margin file is printed. It does not touch the order the set
// keeps.
func (s *Set) SortedVariables() []string {
	out := s.Variables()
	sort.Strings(out)
	return out
}

// Parse reads a margin file: header lines starting with a hash, then one line per
// level giving the variable, the level and the share.
func Parse(source string, r io.Reader) (*Set, error) {
	s := &Set{Source: source, targets: make(map[string]*Target)}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 32*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "#") {
			s.header(strings.TrimSpace(strings.TrimPrefix(text, "#")))
			continue
		}
		if err := s.row(line, strings.Fields(text)); err != nil {
			return nil, err
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %v", source, err)
	}
	if s.Name == "" {
		s.Name = source
	}
	if len(s.order) == 0 {
		return nil, fmt.Errorf("%s: the file holds no margins", source)
	}
	return s, nil
}

// ParseString reads a margin file held in a string.
func ParseString(source, text string) (*Set, error) {
	return Parse(source, strings.NewReader(text))
}

func (s *Set) header(text string) {
	cut := strings.Index(text, ":")
	if cut < 0 {
		return
	}
	key := strings.ToLower(strings.TrimSpace(text[:cut]))
	value := strings.TrimSpace(text[cut+1:])
	switch key {
	case "name":
		s.Name = value
	case "about":
		s.About = value
	}
}

func (s *Set) row(line int, fields []string) error {
	if len(fields) != 3 {
		return fmt.Errorf("%s line %d: a margin row needs 3 fields (variable level share), got %d",
			s.Source, line, len(fields))
	}
	variable, level := fields[0], fields[1]
	share, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return fmt.Errorf("%s line %d: the share reads %q, which is not a number", s.Source, line, fields[2])
	}
	target, ok := s.targets[variable]
	if !ok {
		target = &Target{
			Variable: variable,
			Shares:   make(map[string]float64),
			Lines:    make(map[string]int),
		}
		s.targets[variable] = target
		s.order = append(s.order, variable)
	}
	if held, exists := target.Lines[level]; exists {
		return fmt.Errorf("%s line %d: %s=%s already has a share on line %d",
			s.Source, line, variable, level, held)
	}
	target.Order = append(target.Order, level)
	target.Shares[level] = share
	target.Lines[level] = line
	return nil
}
