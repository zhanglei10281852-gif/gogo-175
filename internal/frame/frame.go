// Package frame holds a respondent-level survey data set.
//
// Every variable is categorical, which is what weighting and crosstabulation
// work on, and the order its levels appear in matters: it is the order the
// margins are written in, the order the crosstab rows come out in, and the order
// a reader expects to see on a page. Levels are therefore numbered in the order
// they are first met in the file and keep those numbers for good.
//
// Survey files arrive collapsed as often as they arrive one line per respondent,
// so a table may declare a frequency column and stand for as many respondents as
// that column says.
package frame

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Frame is one survey data set.
type Frame struct {
	Source string
	Name   string
	About  string

	order   []string
	levels  map[string][]string
	index   map[string]map[string]int
	codes   map[string][]int
	weights []float64
	rows    int

	missingCodes []string
	weightColumn string
	countColumn  string
}

// Rows is how many respondents the frame holds.
func (f *Frame) Rows() int { return f.rows }

// Variables lists the variables in the order the file gave them.
func (f *Frame) Variables() []string {
	out := make([]string, len(f.order))
	copy(out, f.order)
	return out
}

// Has reports whether a variable is in the frame.
func (f *Frame) Has(variable string) bool {
	_, ok := f.levels[variable]
	return ok
}

// Levels lists the levels of a variable in the order they were first met. The
// caller is handed its own copy, because that order is what the margins, the
// weights and the crosstab rows are all lined up on.
func (f *Frame) Levels(variable string) []string {
	held := f.levels[variable]
	out := make([]string, len(held))
	copy(out, held)
	return out
}

// LevelCount is how many levels a variable has.
func (f *Frame) LevelCount(variable string) int { return len(f.levels[variable]) }

// LevelIndex is the number a level was given, or -1 when the variable has no
// such level.
func (f *Frame) LevelIndex(variable, level string) int {
	held, ok := f.index[variable]
	if !ok {
		return -1
	}
	at, ok := held[level]
	if !ok {
		return -1
	}
	return at
}

// Code is the level number recorded for a respondent, or -1 when the answer is
// missing.
func (f *Frame) Code(variable string, row int) int {
	held, ok := f.codes[variable]
	if !ok || row < 0 || row >= len(held) {
		return -1
	}
	return held[row]
}

// Level is the level recorded for a respondent, or the empty string when the
// answer is missing.
func (f *Frame) Level(variable string, row int) string {
	code := f.Code(variable, row)
	if code < 0 {
		return ""
	}
	return f.levels[variable][code]
}

// DesignWeights lists the weight each respondent enters the analysis with before
// any raking. It is the caller's own copy.
func (f *Frame) DesignWeights() []float64 {
	out := make([]float64, len(f.weights))
	copy(out, f.weights)
	return out
}

// Counts is the unweighted number of respondents at each level of a variable.
func (f *Frame) Counts(variable string) []int {
	out := make([]int, len(f.levels[variable]))
	for _, code := range f.codes[variable] {
		if code >= 0 {
			out[code]++
		}
	}
	return out
}

// Missing is how many respondents have no usable answer on a variable.
func (f *Frame) Missing(variable string) int {
	missing := 0
	for _, code := range f.codes[variable] {
		if code < 0 {
			missing++
		}
	}
	return missing
}

// Totals is the weighted total at each level of a variable, using the weights
// supplied.
func (f *Frame) Totals(variable string, weights []float64) ([]float64, error) {
	if len(weights) != f.rows {
		return nil, fmt.Errorf("%d weights for %d respondents", len(weights), f.rows)
	}
	out := make([]float64, len(f.levels[variable]))
	codes, ok := f.codes[variable]
	if !ok {
		return nil, fmt.Errorf("%s is not a variable in %s", variable, f.Name)
	}
	for row, code := range codes {
		if code < 0 {
			continue
		}
		out[code] += weights[row]
	}
	return out, nil
}

// RowsAt lists the respondents recorded at one level of a variable.
func (f *Frame) RowsAt(variable string, level int) []int {
	var out []int
	for row, code := range f.codes[variable] {
		if code == level {
			out = append(out, row)
		}
	}
	return out
}

// Complete reports whether every respondent has a usable answer on all of the
// variables named, which is what weighting on them requires.
func (f *Frame) Complete(variables ...string) bool {
	for _, variable := range variables {
		if f.Missing(variable) > 0 {
			return false
		}
	}
	return true
}

// Summary prints what the frame holds.
func (f *Frame) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "survey    %s\n", f.Name)
	if f.About != "" {
		fmt.Fprintf(&b, "about     %s\n", f.About)
	}
	fmt.Fprintf(&b, "source    %s\n", f.Source)
	fmt.Fprintf(&b, "cases     %d respondents", f.rows)
	if f.countColumn != "" {
		fmt.Fprintf(&b, " (expanded from a %s column)", f.countColumn)
	}
	fmt.Fprintf(&b, "\n")
	if f.weightColumn != "" {
		fmt.Fprintf(&b, "design    weights taken from %s\n", f.weightColumn)
	} else {
		fmt.Fprintf(&b, "design    every respondent enters with a weight of one\n")
	}
	if len(f.missingCodes) > 0 {
		fmt.Fprintf(&b, "missing   %s read as no answer\n", strings.Join(f.missingCodes, ", "))
	}
	fmt.Fprintf(&b, "%-14s %6s %8s %s\n", "variable", "levels", "missing", "counts")
	for _, variable := range f.order {
		counts := f.Counts(variable)
		parts := make([]string, 0, len(counts))
		for i, level := range f.Levels(variable) {
			parts = append(parts, fmt.Sprintf("%s=%d", level, counts[i]))
		}
		fmt.Fprintf(&b, "%-14s %6d %8d %s\n",
			variable, len(counts), f.Missing(variable), strings.Join(parts, " "))
	}
	return b.String()
}

// SortedLevels lists the levels of a variable in alphabetical order, which is
// how an index of a long variable is printed. It does not touch the order the
// frame keeps.
func (f *Frame) SortedLevels(variable string) []string {
	out := f.Levels(variable)
	sort.Strings(out)
	return out
}

// Parse reads a survey data set. Header lines start with a hash and carry
// key-value pairs; the first line that does not is the column heading, and every
// line after it is data.
func Parse(source string, r io.Reader) (*Frame, error) {
	f := &Frame{
		Source: source,
		levels: make(map[string][]string),
		index:  make(map[string]map[string]int),
		codes:  make(map[string][]int),
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	line := 0
	var columns []string
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "#") {
			if err := f.header(line, strings.TrimSpace(strings.TrimPrefix(text, "#"))); err != nil {
				return nil, err
			}
			continue
		}
		if columns == nil {
			var err error
			if columns, err = f.heading(line, strings.Fields(text)); err != nil {
				return nil, err
			}
			continue
		}
		if err := f.row(line, columns, strings.Fields(text)); err != nil {
			return nil, err
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %v", source, err)
	}
	if columns == nil {
		return nil, fmt.Errorf("%s: the file has no column heading", source)
	}
	if f.Name == "" {
		f.Name = source
	}
	if f.rows == 0 {
		return nil, fmt.Errorf("%s: the file holds no respondents", source)
	}
	if len(f.order) == 0 {
		return nil, fmt.Errorf("%s: the file holds no variables", source)
	}
	return f, nil
}

// ParseString reads a data set held in a string.
func ParseString(source, text string) (*Frame, error) {
	return Parse(source, strings.NewReader(text))
}

func (f *Frame) header(line int, text string) error {
	cut := strings.Index(text, ":")
	if cut < 0 {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(text[:cut]))
	value := strings.TrimSpace(text[cut+1:])
	switch key {
	case "name":
		f.Name = value
	case "about":
		f.About = value
	case "missing":
		for _, code := range strings.Split(value, ",") {
			code = strings.TrimSpace(code)
			if code != "" {
				f.missingCodes = append(f.missingCodes, code)
			}
		}
	case "weight":
		f.weightColumn = value
	case "count":
		f.countColumn = value
	}
	return nil
}

func (f *Frame) heading(line int, columns []string) ([]string, error) {
	if len(columns) == 0 {
		return nil, fmt.Errorf("%s line %d: the column heading is empty", f.Source, line)
	}
	seen := make(map[string]bool, len(columns))
	for _, name := range columns {
		if seen[name] {
			return nil, fmt.Errorf("%s line %d: column %s appears twice in the heading", f.Source, line, name)
		}
		seen[name] = true
	}
	for _, special := range []struct {
		kind string
		name string
	}{{"weight", f.weightColumn}, {"count", f.countColumn}} {
		if special.name != "" && !seen[special.name] {
			return nil, fmt.Errorf("%s line %d: the %s column %s is not in the heading",
				f.Source, line, special.kind, special.name)
		}
	}
	for _, name := range columns {
		if name == f.weightColumn || name == f.countColumn {
			continue
		}
		f.order = append(f.order, name)
		f.levels[name] = nil
		f.index[name] = make(map[string]int)
	}
	return columns, nil
}

func (f *Frame) row(line int, columns, fields []string) error {
	if len(fields) != len(columns) {
		return fmt.Errorf("%s line %d: %d fields for %d columns", f.Source, line, len(fields), len(columns))
	}
	values := make(map[string]string, len(columns))
	for i, name := range columns {
		values[name] = fields[i]
	}

	count := 1
	if f.countColumn != "" {
		parsed, err := strconv.Atoi(values[f.countColumn])
		if err != nil {
			return fmt.Errorf("%s line %d: the %s column reads %q, which is not a whole number",
				f.Source, line, f.countColumn, values[f.countColumn])
		}
		if parsed < 0 {
			return fmt.Errorf("%s line %d: the %s column reads %d; a frequency cannot be negative",
				f.Source, line, f.countColumn, parsed)
		}
		count = parsed
	}
	weight := 1.0
	if f.weightColumn != "" {
		parsed, err := strconv.ParseFloat(values[f.weightColumn], 64)
		if err != nil {
			return fmt.Errorf("%s line %d: the %s column reads %q, which is not a number",
				f.Source, line, f.weightColumn, values[f.weightColumn])
		}
		if parsed <= 0 {
			return fmt.Errorf("%s line %d: the %s column reads %g; a design weight must be positive",
				f.Source, line, f.weightColumn, parsed)
		}
		weight = parsed
	}
	// The categories on the line are recorded whatever its frequency says. A
	// category a survey met nobody in is still a category the survey had, and
	// leaving it out would quietly turn a margin that covers it into a margin
	// that names a level the data does not have.
	codes := make([]int, 0, len(f.order))
	for _, variable := range f.order {
		codes = append(codes, f.encode(variable, values[variable]))
	}
	if count == 0 {
		return nil
	}
	for i := 0; i < count; i++ {
		for j, variable := range f.order {
			f.codes[variable] = append(f.codes[variable], codes[j])
		}
		f.weights = append(f.weights, weight)
		f.rows++
	}
	return nil
}

// encode turns an answer into a level number, adding the level the first time it
// is met. A missing code is recorded as no answer.
func (f *Frame) encode(variable, value string) int {
	for _, code := range f.missingCodes {
		if value == code {
			return -1
		}
	}
	if at, ok := f.index[variable][value]; ok {
		return at
	}
	at := len(f.levels[variable])
	f.levels[variable] = append(f.levels[variable], value)
	f.index[variable][value] = at
	return at
}
