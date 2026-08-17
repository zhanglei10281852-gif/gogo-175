# Rimweight

Rimweight weights a survey sample to a set of population margins and reads
weighted tables off the result. It is a command line tool written in Go with
nothing outside the standard library, and it does not touch the network.

A sample never comes out looking like the population. Rimweight fixes that the
way pollsters do: iterative proportional fitting, or rim weighting, which scales
the weight of everybody at each level of each margin in turn until the margin
carries the share of the population it should, and goes round again until all of
them do at once. What that buys in representativeness it pays for in precision,
so the tool also reports the design effect, the effective sample size, and what
a cap on the weights would do to both.

## Building

```
go build ./cmd/rimweight
```

or, with Docker:

```
docker build -t rimweight .
docker run --rm rimweight check -dataset omnibus
```

The build stage checks the formatting, runs `go vet` and runs the tests, so a
successful image is a green one.

## Commands

```
rimweight survey    -dataset omnibus
rimweight targets   -dataset omnibus
rimweight rake      -dataset omnibus [-cap 1.5] [-shares brand]
rimweight crosstab  -dataset omnibus -row region -col brand [-unweighted]
rimweight check     -dataset omnibus
rimweight datasets
rimweight help
```

Data can come from a file instead of a built-in data set:

```
rimweight rake -file wave14.dat -margins census.margins
```

Exit codes are worth reading: `0` means the command succeeded, `1` means it ran
and found something wrong with the survey or the margins, and `2` means the
command line itself was not understood.

## File formats

A survey data file is whitespace separated with a column heading. Lines starting
with a hash carry key-value pairs before the heading:

```
# name: National omnibus, wave 14
# about: 800 face-to-face interviews
# missing: -, 99
# count: n
# weight: dw
region   age     sex      brand    n
north    18-34   female   alpha    44
north    18-34   male     alpha    30
```

`count` names a frequency column, so one line can stand for many respondents.
`weight` names a design weight column. `missing` lists the codes that mean no
answer. Every variable is categorical, and the order its categories are first met
in the file is the order they keep: it is the order the margins are lined up on
and the order a crosstab comes out in.

A margin file gives one line per category:

```
# name: Census mid-year estimates
region north 0.31
region south 0.24
region east  0.27
region west  0.18
age 18-34 0.34
age 35-54 0.35
age 55+   0.31
```

Margins are checked hard before they are used. They must name categories the data
has, cover every category the data has, be positive, and add up to the whole
population. A set of shares that adds up to nine tenths is not a rounding error;
it means the sample would be weighted to a population nine tenths the size, and
the raking would never settle.

## What the numbers mean

`deff` is the design effect, the factor by which the spread of the weights
inflates the variance of an estimate. `neff` is the effective sample size, the
number of unweighted interviews that would carry as much information; every
confidence interval the tool prints is built on it rather than on the number of
interviews.

`-cap X` trims the weights at X times the mean weight. Trimming pulls the largest
weights down and hands what was taken off back to everybody else, so that the
weighted base stays where it was: the base is the population the survey stands
for, and every figure quoted off the survey is a share of it. Trimming does move
the margins a little, which is the trade it is, and the report shows by how much.

The chi-square test in a crosstab is computed on the unweighted interview counts,
not on the weighted figures. A test on weighted figures would treat the weighted
base as a number of interviews, and would call differences significant on the
strength of a handful of heavily weighted respondents.

## Built-in data sets

- `omnibus` — 800 interviews with regional, age and sex margins.
- `omnibus-badtargets` — the same 800 interviews with regional shares copied off
  a worksheet, which add up to nine tenths.
- `sparse` — 40 interviews from a regional pilot, thin enough that the crosstab
  says so.

## Layout

```
cmd/rimweight       the command
internal/frame      respondent-level survey data
internal/margin     population margins and the checks on them
internal/rake       iterative proportional fitting
internal/weight     design effect, effective sample size, trimming
internal/crosstab   weighted crosstabulation and the chi-square test
internal/stat       chi-square tail and normal quantile
internal/dataset    the data sets that ship with the tool
internal/report     layout
internal/cli        the command line
```

This is a study project. The figures in the built-in data sets are made up.
