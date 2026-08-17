package stat

import (
	"math"
	"testing"
)

// evenTail is the chi-square upper tail on an even number of degrees of freedom,
// which has a closed form: exp(-x/2) times the first df/2 terms of the series for
// exp(x/2). It needs no special functions at all, so it is an independent check
// on the incomplete gamma the tool actually uses.
func evenTail(x float64, df int) float64 {
	half := x / 2
	sum, term := 1.0, 1.0
	for k := 1; k < df/2; k++ {
		term *= half / float64(k)
		sum += term
	}
	return math.Exp(-half) * sum
}

// TestChiSquareUpperTailAgreesWithTheTable covers the value of the tail rather
// than its shape. A chi-square variate on df degrees of freedom is a gamma
// variate of shape df/2 and scale two, so the tail is the upper incomplete gamma
// at half the degrees of freedom and half the statistic. Reading it at the
// degrees of freedom themselves gives the tail of a chi-square on twice as many,
// which is a probability, falls with the statistic and rises with the degrees of
// freedom exactly as it should, and is wrong: it is systematically too large, so
// every table this tool prints understates how unusual it is and differences that
// are there are reported as not significant.
func TestChiSquareUpperTailAgreesWithTheTable(t *testing.T) {
	// The published five per cent points of the distribution.
	critical := []struct {
		df int
		x  float64
		p  float64
	}{
		{1, 3.841459, 0.05},
		{2, 5.991465, 0.05},
		{3, 7.814728, 0.05},
		{4, 9.487729, 0.05},
		{5, 11.070498, 0.05},
		{6, 12.591587, 0.05},
		{10, 18.307038, 0.05},
		{20, 31.410433, 0.05},
		{1, 6.634897, 0.01},
		{2, 9.210340, 0.01},
		{4, 13.276704, 0.01},
		{6, 16.811894, 0.01},
		{12, 26.216967, 0.01},
		{1, 10.827566, 0.001},
		{2, 13.815511, 0.001},
		{6, 22.457744, 0.001},
		{1, 0.454936, 0.50},
		{2, 1.386294, 0.50},
		{4, 3.356694, 0.50},
		{6, 5.348121, 0.50},
		{2, 0.210721, 0.90},
		{6, 2.204131, 0.90},
	}
	for _, c := range critical {
		got, err := ChiSquareUpperTail(c.x, c.df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail(%g,%d): %v", c.x, c.df, err)
		}
		if math.Abs(got-c.p) > 1e-6 {
			t.Errorf("a statistic of %g on %d degrees of freedom gives p=%.8f, want %.8f",
				c.x, c.df, got, c.p)
		}
	}

	// On one degree of freedom the tail is the complementary error function, which
	// the standard library computes independently.
	for _, x := range []float64{0.1, 0.5, 1, 2, 3.841459, 6.634897, 12, 25} {
		got, err := ChiSquareUpperTail(x, 1)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail(%g,1): %v", x, err)
		}
		want := math.Erfc(math.Sqrt(x / 2))
		if math.Abs(got-want) > 1e-10 {
			t.Errorf("ChiSquareUpperTail(%g,1)=%.12g, want %.12g", x, got, want)
		}
	}

	// On an even number of degrees of freedom the tail is a finite sum, which
	// needs nothing but exp.
	for _, df := range []int{2, 4, 6, 8, 10, 12, 20} {
		for _, x := range []float64{0.25, 1, 2.5, 5, 9, 14, 20, 33} {
			got, err := ChiSquareUpperTail(x, df)
			if err != nil {
				t.Fatalf("ChiSquareUpperTail(%g,%d): %v", x, df, err)
			}
			want := evenTail(x, df)
			if math.Abs(got-want) > 1e-10*math.Max(1, want) {
				t.Errorf("ChiSquareUpperTail(%g,%d)=%.12g, want %.12g", x, df, got, want)
			}
		}
	}
	// Two degrees of freedom is the simplest of those: the tail is exp(-x/2).
	for _, x := range []float64{0.5, 2, 5, 11} {
		got, err := ChiSquareUpperTail(x, 2)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail(%g,2): %v", x, err)
		}
		if math.Abs(got-math.Exp(-x/2)) > 1e-12 {
			t.Errorf("ChiSquareUpperTail(%g,2)=%.12g, want %.12g", x, got, math.Exp(-x/2))
		}
	}

	// The table the tool is built to print: brand by region in the omnibus is
	// 17.305734 on six degrees of freedom, which is significant at one per cent.
	got, err := ChiSquareUpperTail(17.305734, 6)
	if err != nil {
		t.Fatalf("ChiSquareUpperTail: %v", err)
	}
	if math.Abs(got-0.008223) > 1e-5 {
		t.Fatalf("p=%.8f for 17.305734 on 6 degrees of freedom, want about 0.008223", got)
	}
	if got >= 0.01 {
		t.Fatalf("p=%.8f, so an association significant at one per cent is not reported as one", got)
	}
	if Verdict(got) != "(significant at 1%)" {
		t.Fatalf("the verdict on p=%.8f reads %q", got, Verdict(got))
	}

	// Reading the tail at the degrees of freedom instead of half of them is the
	// tail on twice as many, which is much larger at every point that matters.
	for _, c := range []struct {
		df int
		x  float64
	}{{6, 17.305734}, {1, 3.841459}, {4, 9.487729}, {2, 5.991465}} {
		right, err := ChiSquareUpperTail(c.x, c.df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail: %v", err)
		}
		doubled, err := ChiSquareUpperTail(c.x, 2*c.df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail: %v", err)
		}
		if right >= doubled {
			t.Fatalf("the tail on %d degrees of freedom is %g and on %d it is %g",
				c.df, right, 2*c.df, doubled)
		}
	}

	// The tail is a proper probability: it starts at one and falls to nothing.
	for _, df := range []int{1, 2, 3, 6, 15} {
		one, err := ChiSquareUpperTail(0, df)
		if err != nil || one != 1 {
			t.Fatalf("ChiSquareUpperTail(0,%d)=%g err=%v", df, one, err)
		}
		tiny, err := ChiSquareUpperTail(1e-9, df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail: %v", err)
		}
		if tiny > 1 || tiny < 0.999 {
			t.Fatalf("a statistic of a billionth on %d degrees of freedom gives p=%g", df, tiny)
		}
	}
}
