// Package cli is the command line of the tool.
//
// The commands follow the order the work is done in: look at the sample, look at
// the margins, rake, then read a table off the weighted data. Each of them can be
// run on its own, because in practice each of them is what somebody wants to
// argue about.
//
// Three exit codes are used and they mean different things. Nought is success.
// One means the command was understood and carried out, and the answer is that
// something is wrong with the survey or the margins. Two means the command line
// itself was not understood.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"rimweight/internal/crosstab"
	"rimweight/internal/dataset"
	"rimweight/internal/frame"
	"rimweight/internal/margin"
	"rimweight/internal/rake"
	"rimweight/internal/report"
	"rimweight/internal/weight"
)

// The exit codes the tool uses.
const (
	ExitOK      = 0
	ExitProblem = 1
	ExitUsage   = 2
)

const usage = `rimweight - survey weighting and weighted crosstabulation

usage: rimweight <command> [options]

commands
  survey      describe a survey data set and index its answer categories
  targets     show the population margins and how far the sample sits from them
  rake        weight the sample to the margins and report what the weights cost
  crosstab    cross-tabulate two variables on the weighted data
  check       run the whole pipeline and check the result against the margins
  datasets    list the data sets that ship with the tool
  help        print this text

where the data comes from
  -dataset NAME   use a data set that ships with the tool
  -file PATH      read a survey data file
  -margins PATH   read a margin file

options
  -cap X          trim weights at X times the mean weight (rake, crosstab, check)
  -row NAME       the row variable of a crosstab
  -col NAME       the column variable of a crosstab
  -shares NAME    also report the weighted shares of a variable (rake)
  -unweighted     use the design weights instead of raking (crosstab)

exit codes
  0 the command succeeded
  1 the command ran and found something wrong with the survey or the margins
  2 the command line was not understood
`

// Run carries out one command line and answers with the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}
	switch args[0] {
	case "survey":
		return surveyCmd(args[1:], stdout, stderr)
	case "targets":
		return targetsCmd(args[1:], stdout, stderr)
	case "rake":
		return rakeCmd(args[1:], stdout, stderr)
	case "crosstab":
		return crosstabCmd(args[1:], stdout, stderr)
	case "check":
		return checkCmd(args[1:], stdout, stderr)
	case "datasets":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "rimweight datasets takes no arguments\n")
			return ExitUsage
		}
		fmt.Fprint(stdout, dataset.Catalogue())
		return ExitOK
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "rimweight: %s is not a command\n\n%s", args[0], usage)
		return ExitUsage
	}
}

// source is where a command is to read its data and margins from.
type source struct {
	dataset string
	data    string
	margins string
}

func (s *source) register(fs *flag.FlagSet) {
	fs.StringVar(&s.dataset, "dataset", "", "a data set that ships with the tool")
	fs.StringVar(&s.data, "file", "", "a survey data file")
	fs.StringVar(&s.margins, "margins", "", "a margin file")
}

// load reads the survey data and, when there is any, the margins.
func (s *source) load() (*frame.Frame, *margin.Set, error) {
	switch {
	case s.dataset != "" && (s.data != "" || s.margins != ""):
		return nil, nil, fmt.Errorf("give either -dataset or -file, not both")
	case s.dataset != "":
		return dataset.Load(s.dataset)
	case s.data != "":
		f, err := readFrame(s.data)
		if err != nil {
			return nil, nil, err
		}
		if s.margins == "" {
			return f, nil, nil
		}
		set, err := readMargins(s.margins)
		if err != nil {
			return nil, nil, err
		}
		return f, set, nil
	case s.margins != "":
		return nil, nil, fmt.Errorf("-margins needs a -file to go with it")
	default:
		return nil, nil, fmt.Errorf("nothing to read: give -dataset %s, or -file with a survey data file",
			strings.Join(dataset.Names(), "|"))
	}
}

func readFrame(path string) (*frame.Frame, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return frame.Parse(path, file)
}

func readMargins(path string) (*margin.Set, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return margin.Parse(path, file)
}

// parse runs a flag set and turns a parse failure into the usage exit code.
func parse(fs *flag.FlagSet, args []string, stderr io.Writer) (bool, int) {
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return false, ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "rimweight %s: %s is not an option\n", fs.Name(), fs.Arg(0))
		return false, ExitUsage
	}
	return true, ExitOK
}

func surveyCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("survey", flag.ContinueOnError)
	var src source
	src.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	f, _, err := src.load()
	if err != nil {
		fmt.Fprintf(stderr, "rimweight survey: %v\n", err)
		return ExitUsage
	}
	fmt.Fprint(stdout, report.Survey(f))
	return ExitOK
}

func targetsCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("targets", flag.ContinueOnError)
	var src source
	src.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	f, set, err := src.load()
	if err != nil {
		fmt.Fprintf(stderr, "rimweight targets: %v\n", err)
		return ExitUsage
	}
	if set == nil {
		fmt.Fprintf(stderr, "rimweight targets: there are no margins; give -margins with a margin file\n")
		return ExitUsage
	}
	fmt.Fprint(stdout, report.Margins(set, f))
	if err := set.Validate(f); err != nil {
		fmt.Fprintf(stdout, "check     %v\n", err)
		return ExitProblem
	}
	fmt.Fprintf(stdout, "check     the margins can be used on this data\n")
	return ExitOK
}

// weighted is everything a weighting run produced.
type weighted struct {
	rake    *rake.Result
	weights []float64
	summary weight.Summary
	trimmed bool
	trim    weight.TrimReport
}

// tolerance is how far a margin may sit from its target. Trimming moves the
// margins on purpose, so a trimmed run is held to a wider mark than an
// untrimmed one.
func (w weighted) tolerance() float64 {
	if w.trimmed {
		return report.DriftTolerance
	}
	return report.AchievedTolerance
}

// usable reports whether the run produced weights worth quoting figures from.
func (w weighted) usable() bool {
	return w.rake.Converged && (!w.trimmed || w.trim.HeldBase())
}

// weigh validates the margins and rakes, trimming when a cap was asked for.
func weigh(f *frame.Frame, set *margin.Set, ceiling float64, stdout io.Writer) (weighted, error) {
	if err := set.Validate(f); err != nil {
		return weighted{}, err
	}
	result, err := rake.Run(f, set)
	if err != nil {
		return weighted{}, err
	}
	out := weighted{rake: result, weights: result.Weights}
	if ceiling > 0 {
		trim, err := weight.Trim(out.weights, ceiling)
		if err != nil {
			return weighted{}, err
		}
		fmt.Fprint(stdout, trim.Render())
		out.trimmed = true
		out.trim = trim
		out.weights = trim.Weights
	}
	summary, err := weight.Summarise(out.weights)
	if err != nil {
		return weighted{}, err
	}
	out.summary = summary
	return out, nil
}

func rakeCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rake", flag.ContinueOnError)
	var src source
	src.register(fs)
	ceiling := fs.Float64("cap", 0, "trim weights at this many mean weights")
	shares := fs.String("shares", "", "also report the weighted shares of this variable")
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	f, set, err := src.load()
	if err != nil {
		fmt.Fprintf(stderr, "rimweight rake: %v\n", err)
		return ExitUsage
	}
	if set == nil {
		fmt.Fprintf(stderr, "rimweight rake: there are no margins to rake to; give -margins with a margin file\n")
		return ExitUsage
	}
	run, err := weigh(f, set, *ceiling, stdout)
	if err != nil {
		fmt.Fprintf(stdout, "rimweight rake: %v\n", err)
		return ExitProblem
	}
	fmt.Fprint(stdout, report.Weighting(run.rake, run.summary))
	fmt.Fprintf(stdout, "\n")
	achieved, landed, err := report.Achieved(f, set, run.weights, run.tolerance())
	if err != nil {
		fmt.Fprintf(stdout, "rimweight rake: %v\n", err)
		return ExitProblem
	}
	fmt.Fprint(stdout, achieved)
	if *shares != "" {
		text, err := report.Shares(f, *shares, run.weights, run.summary)
		if err != nil {
			fmt.Fprintf(stderr, "rimweight rake: %v\n", err)
			return ExitUsage
		}
		fmt.Fprintf(stdout, "\n")
		fmt.Fprint(stdout, text)
	}
	if !run.usable() || !landed {
		return ExitProblem
	}
	return ExitOK
}

func crosstabCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("crosstab", flag.ContinueOnError)
	var src source
	src.register(fs)
	row := fs.String("row", "", "the row variable")
	col := fs.String("col", "", "the column variable")
	ceiling := fs.Float64("cap", 0, "trim weights at this many mean weights")
	unweighted := fs.Bool("unweighted", false, "use the design weights instead of raking")
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	if *row == "" || *col == "" {
		fmt.Fprintf(stderr, "rimweight crosstab: both -row and -col are needed\n")
		return ExitUsage
	}
	f, set, err := src.load()
	if err != nil {
		fmt.Fprintf(stderr, "rimweight crosstab: %v\n", err)
		return ExitUsage
	}
	weights := f.DesignWeights()
	usable := true
	if !*unweighted {
		if set == nil {
			fmt.Fprintf(stderr, "rimweight crosstab: there are no margins to weight to; add -margins or -unweighted\n")
			return ExitUsage
		}
		run, err := weigh(f, set, *ceiling, stdout)
		if err != nil {
			fmt.Fprintf(stdout, "rimweight crosstab: %v\n", err)
			return ExitProblem
		}
		weights, usable = run.weights, run.usable()
	}
	table, err := crosstab.Build(f, weights, *row, *col, set)
	if err != nil {
		fmt.Fprintf(stderr, "rimweight crosstab: %v\n", err)
		return ExitUsage
	}
	fmt.Fprint(stdout, report.Crosstab(table))
	if !usable {
		return ExitProblem
	}
	return ExitOK
}

func checkCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var src source
	src.register(fs)
	ceiling := fs.Float64("cap", 0, "trim weights at this many mean weights")
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	f, set, err := src.load()
	if err != nil {
		fmt.Fprintf(stderr, "rimweight check: %v\n", err)
		return ExitUsage
	}
	if set == nil {
		fmt.Fprintf(stderr, "rimweight check: there are no margins to check against; give -margins with a margin file\n")
		return ExitUsage
	}

	fmt.Fprint(stdout, report.Survey(f))
	fmt.Fprintf(stdout, "\n")
	fmt.Fprint(stdout, report.Margins(set, f))
	fmt.Fprintf(stdout, "\n")

	run, err := weigh(f, set, *ceiling, stdout)
	if err != nil {
		fmt.Fprintf(stdout, "rimweight check: %v\n", err)
		return ExitProblem
	}
	fmt.Fprint(stdout, report.Weighting(run.rake, run.summary))
	fmt.Fprintf(stdout, "\n")

	achieved, landed, err := report.Achieved(f, set, run.weights, run.tolerance())
	if err != nil {
		fmt.Fprintf(stdout, "rimweight check: %v\n", err)
		return ExitProblem
	}
	fmt.Fprint(stdout, achieved)

	variables := set.Variables()
	if len(variables) >= 2 {
		table, err := crosstab.Build(f, run.weights, variables[0], variables[1], set)
		if err != nil {
			fmt.Fprintf(stdout, "rimweight check: %v\n", err)
			return ExitProblem
		}
		fmt.Fprintf(stdout, "\n")
		fmt.Fprint(stdout, report.Crosstab(table))
	}

	text, err := report.Shares(f, variables[0], run.weights, run.summary)
	if err != nil {
		fmt.Fprintf(stdout, "rimweight check: %v\n", err)
		return ExitProblem
	}
	fmt.Fprintf(stdout, "\n")
	fmt.Fprint(stdout, text)

	fmt.Fprintf(stdout, "\n")
	switch {
	case !run.rake.Converged:
		fmt.Fprintf(stdout, "verdict   the raking did not settle, so these weights should not be used\n")
		return ExitProblem
	case run.trimmed && !run.trim.HeldBase():
		fmt.Fprintf(stdout, "verdict   trimming left the weighted base at %.4f instead of %.4f, so the sample now stands for a different population\n",
			run.trim.BaseAfter, run.trim.BaseBefore)
		return ExitProblem
	case !landed:
		fmt.Fprintf(stdout, "verdict   the weighted margins do not match the targets they were raked to\n")
		return ExitProblem
	default:
		fmt.Fprintf(stdout, "verdict   the sample is weighted to its margins and the weights are usable\n")
		return ExitOK
	}
}
