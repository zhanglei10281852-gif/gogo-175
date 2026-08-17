// Package stat holds the handful of distribution functions the analysis needs.
//
// A crosstab is not worth reading without a tail probability next to it, and a
// share is not worth reading without a confidence interval, so both have to be
// computable here rather than looked up in a printed table. The chi-square tail
// is the regularised upper incomplete gamma function; the normal quantile is a
// rational approximation good to well under a thousandth of a standard
// deviation, which is far tighter than any survey needs.
package stat

import (
	"fmt"
	"math"
)

// gammaSeriesLimit bounds the two expansions. Both converge in far fewer terms
// than this for the arguments a survey produces; the bound is there so a
// pathological argument stops instead of spinning.
const gammaSeriesLimit = 500

// gammaEpsilon is the relative accuracy the expansions are carried to.
const gammaEpsilon = 3e-16

// LnGamma is the natural logarithm of the gamma function, by the Lanczos
// approximation.
func LnGamma(x float64) float64 {
	coefficients := [...]float64{
		76.18009172947146, -86.50532032941677, 24.01409824083091,
		-1.231739572450155, 0.1208650973866179e-2, -0.5395239384953e-5,
	}
	y := x
	tmp := x + 5.5
	tmp -= (x + 0.5) * math.Log(tmp)
	series := 1.000000000190015
	for _, c := range coefficients {
		y++
		series += c / y
	}
	return -tmp + math.Log(2.5066282746310005*series/x)
}

// gammaSeries is the series expansion of the regularised lower incomplete gamma
// function, which converges quickly when x is small relative to a.
func gammaSeries(a, x float64) (float64, error) {
	if x == 0 {
		return 0, nil
	}
	ap := a
	sum := 1 / a
	term := sum
	for n := 0; n < gammaSeriesLimit; n++ {
		ap++
		term *= x / ap
		sum += term
		if math.Abs(term) < math.Abs(sum)*gammaEpsilon {
			return sum * math.Exp(-x+a*math.Log(x)-LnGamma(a)), nil
		}
	}
	return 0, fmt.Errorf("the incomplete gamma series did not converge for a=%g x=%g", a, x)
}

// gammaFraction is the continued fraction for the regularised upper incomplete
// gamma function, which converges quickly when x is large relative to a.
func gammaFraction(a, x float64) (float64, error) {
	const tiny = 1e-300
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i <= gammaSeriesLimit; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		step := d * c
		h *= step
		if math.Abs(step-1) < gammaEpsilon {
			return math.Exp(-x+a*math.Log(x)-LnGamma(a)) * h, nil
		}
	}
	return 0, fmt.Errorf("the incomplete gamma fraction did not converge for a=%g x=%g", a, x)
}

// GammaP is the regularised lower incomplete gamma function P(a, x).
func GammaP(a, x float64) (float64, error) {
	if a <= 0 {
		return 0, fmt.Errorf("the shape parameter must be positive, got %g", a)
	}
	if x < 0 {
		return 0, fmt.Errorf("the argument must not be negative, got %g", x)
	}
	if x < a+1 {
		return gammaSeries(a, x)
	}
	q, err := gammaFraction(a, x)
	if err != nil {
		return 0, err
	}
	return 1 - q, nil
}

// GammaQ is the regularised upper incomplete gamma function Q(a, x), which is
// one minus P(a, x).
func GammaQ(a, x float64) (float64, error) {
	if a <= 0 {
		return 0, fmt.Errorf("the shape parameter must be positive, got %g", a)
	}
	if x < 0 {
		return 0, fmt.Errorf("the argument must not be negative, got %g", x)
	}
	if x < a+1 {
		p, err := gammaSeries(a, x)
		if err != nil {
			return 0, err
		}
		return 1 - p, nil
	}
	return gammaFraction(a, x)
}

// ChiSquareUpperTail is the probability that a chi-square variate on df degrees
// of freedom exceeds x. A chi-square variate on df degrees of freedom is a gamma
// variate with shape df/2 and scale two, so the tail is Q(df/2, x/2).
func ChiSquareUpperTail(x float64, df int) (float64, error) {
	if df < 1 {
		return 0, fmt.Errorf("a chi-square test needs at least one degree of freedom, got %d", df)
	}
	if x < 0 {
		return 0, fmt.Errorf("a chi-square statistic cannot be negative, got %g", x)
	}
	if x == 0 {
		return 1, nil
	}
	return GammaQ(float64(df)/2, x/2)
}

// NormalQuantile is the value below which a standard normal variate falls with
// probability p, by the rational approximation of Wichura's algorithm as
// tabulated by Acklam.
func NormalQuantile(p float64) (float64, error) {
	if p <= 0 || p >= 1 {
		return 0, fmt.Errorf("a quantile needs a probability strictly between 0 and 1, got %g", p)
	}
	a := [...]float64{-3.969683028665376e+01, 2.209460984245205e+02, -2.759285104469687e+02,
		1.383577518672690e+02, -3.066479806614716e+01, 2.506628277459239e+00}
	b := [...]float64{-5.447609879822406e+01, 1.615858368580409e+02, -1.556989798598866e+02,
		6.680131188771972e+01, -1.328068155288572e+01}
	c := [...]float64{-7.784894002430293e-03, -3.223964580411365e-01, -2.400758277161838e+00,
		-2.549732539343734e+00, 4.374664141464968e+00, 2.938163982698783e+00}
	d := [...]float64{7.784695709041462e-03, 3.224671290700398e-01, 2.445134137142996e+00,
		3.754408661907416e+00}
	const low, high = 0.02425, 1 - 0.02425
	switch {
	case p < low:
		q := math.Sqrt(-2 * math.Log(p))
		return (((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) /
			((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1), nil
	case p <= high:
		q := p - 0.5
		r := q * q
		return (((((a[0]*r+a[1])*r+a[2])*r+a[3])*r+a[4])*r + a[5]) * q /
			(((((b[0]*r+b[1])*r+b[2])*r+b[3])*r+b[4])*r + 1), nil
	default:
		q := math.Sqrt(-2 * math.Log(1-p))
		return -(((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) /
			((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1), nil
	}
}

// ZFor is the two-sided normal multiplier for a confidence level, so 0.95 gives
// the familiar 1.96.
func ZFor(confidence float64) (float64, error) {
	if confidence <= 0 || confidence >= 1 {
		return 0, fmt.Errorf("a confidence level must lie strictly between 0 and 1, got %g", confidence)
	}
	return NormalQuantile(1 - (1-confidence)/2)
}

// Verdict puts a tail probability in the words a report uses. The thresholds are
// the conventional ones; nothing here decides whether a difference matters, only
// whether the sample is large enough to see it.
func Verdict(p float64) string {
	switch {
	case math.IsNaN(p):
		return "(no tail probability could be computed)"
	case p < 0.001:
		return "(significant at 0.1%)"
	case p < 0.01:
		return "(significant at 1%)"
	case p < 0.05:
		return "(significant at 5%)"
	case p < 0.10:
		return "(significant at 10% only)"
	default:
		return "(not significant)"
	}
}
