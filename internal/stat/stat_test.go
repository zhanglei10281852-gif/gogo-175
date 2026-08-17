package stat

import (
	"math"
	"strings"
	"testing"
)

func TestLnGammaOnKnownValues(t *testing.T) {
	cases := []struct {
		x    float64
		want float64
	}{
		{1, 0},
		{2, 0},
		{3, math.Log(2)},
		{4, math.Log(6)},
		{5, math.Log(24)},
		{0.5, math.Log(math.Sqrt(math.Pi))},
		{1.5, math.Log(math.Sqrt(math.Pi) / 2)},
	}
	for _, c := range cases {
		got := LnGamma(c.x)
		if math.Abs(got-c.want) > 1e-12*(1+math.Abs(c.want)) {
			t.Errorf("LnGamma(%g)=%.15g, want %.15g", c.x, got, c.want)
		}
	}
	// The function grows, so the factorials it stands for are increasing.
	for x := 2.0; x < 40; x += 0.5 {
		if LnGamma(x+0.5) <= LnGamma(x) {
			t.Fatalf("LnGamma is not increasing at %g", x)
		}
	}
}

func TestGammaPAndGammaQAddToOne(t *testing.T) {
	for _, a := range []float64{0.25, 0.5, 1, 1.5, 2, 3, 5, 7.5, 12, 30, 80} {
		for _, x := range []float64{0, 0.01, 0.3, 1, 2.5, 6, 11, 25, 60, 150} {
			p, err := GammaP(a, x)
			if err != nil {
				t.Fatalf("GammaP(%g,%g): %v", a, x, err)
			}
			q, err := GammaQ(a, x)
			if err != nil {
				t.Fatalf("GammaQ(%g,%g): %v", a, x, err)
			}
			if p < 0 || p > 1 || q < 0 || q > 1 {
				t.Fatalf("GammaP(%g,%g)=%g GammaQ=%g; both must be probabilities", a, x, p, q)
			}
			if math.Abs(p+q-1) > 1e-12 {
				t.Fatalf("GammaP(%g,%g)+GammaQ=%.15g, want 1", a, x, p+q)
			}
		}
	}
	// P rises with x and Q falls with it.
	for _, a := range []float64{0.5, 2, 6, 20} {
		previous := -1.0
		for x := 0.0; x < 60; x += 0.5 {
			p, err := GammaP(a, x)
			if err != nil {
				t.Fatalf("GammaP(%g,%g): %v", a, x, err)
			}
			if p < previous {
				t.Fatalf("GammaP(%g,.) fell from %g to %g at x=%g", a, previous, p, x)
			}
			previous = p
		}
	}
	// An exponential tail is the case that can be checked by hand: with a shape
	// of one, Q is exp(-x).
	for _, x := range []float64{0.5, 1, 2, 4, 9} {
		q, err := GammaQ(1, x)
		if err != nil {
			t.Fatalf("GammaQ(1,%g): %v", x, err)
		}
		if math.Abs(q-math.Exp(-x)) > 1e-12 {
			t.Fatalf("GammaQ(1,%g)=%.15g, want %.15g", x, q, math.Exp(-x))
		}
	}
}

func TestGammaRefusesImpossibleArguments(t *testing.T) {
	for _, c := range []struct {
		a, x float64
		want string
	}{
		{0, 1, "positive"},
		{-2, 1, "positive"},
		{1, -1, "negative"},
	} {
		if _, err := GammaP(c.a, c.x); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("GammaP(%g,%g) gave %v", c.a, c.x, err)
		}
		if _, err := GammaQ(c.a, c.x); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("GammaQ(%g,%g) gave %v", c.a, c.x, err)
		}
	}
}

// TestChiSquareUpperTailIsAProbability checks the shape of the tail rather than
// any one value of it: a statistic of nought is never exceeded, the tail falls as
// the statistic grows, it rises as the degrees of freedom grow, and it never
// leaves the unit interval.
func TestChiSquareUpperTailIsAProbability(t *testing.T) {
	for _, df := range []int{1, 2, 3, 4, 6, 9, 12, 20, 40} {
		p, err := ChiSquareUpperTail(0, df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail(0,%d): %v", df, err)
		}
		if p != 1 {
			t.Fatalf("a statistic of nought on %d degrees of freedom gives p=%g, want 1", df, p)
		}
		previous := 2.0
		for x := 0.25; x < 120; x += 0.25 {
			p, err := ChiSquareUpperTail(x, df)
			if err != nil {
				t.Fatalf("ChiSquareUpperTail(%g,%d): %v", x, df, err)
			}
			if p < 0 || p > 1 {
				t.Fatalf("ChiSquareUpperTail(%g,%d)=%g", x, df, p)
			}
			if p > previous {
				t.Fatalf("the tail on %d degrees of freedom rose from %g to %g at x=%g",
					df, previous, p, x)
			}
			previous = p
		}
	}
	// More degrees of freedom means more room for scatter, so the same statistic
	// is less remarkable.
	for _, x := range []float64{1, 3, 7, 15, 30} {
		previous := -1.0
		for _, df := range []int{1, 2, 3, 4, 6, 9, 12, 20} {
			p, err := ChiSquareUpperTail(x, df)
			if err != nil {
				t.Fatalf("ChiSquareUpperTail(%g,%d): %v", x, df, err)
			}
			if p < previous {
				t.Fatalf("a statistic of %g became less likely at %d degrees of freedom: %g after %g",
					x, df, p, previous)
			}
			previous = p
		}
	}
	// A very large statistic is all but impossible whatever the degrees of freedom.
	for _, df := range []int{1, 4, 12} {
		p, err := ChiSquareUpperTail(400, df)
		if err != nil {
			t.Fatalf("ChiSquareUpperTail(400,%d): %v", df, err)
		}
		if p > 1e-6 {
			t.Fatalf("p=%g for a statistic of 400 on %d degrees of freedom", p, df)
		}
	}
}

func TestChiSquareUpperTailRefusesImpossibleArguments(t *testing.T) {
	if _, err := ChiSquareUpperTail(1, 0); err == nil ||
		!strings.Contains(err.Error(), "at least one degree of freedom") {
		t.Errorf("no degrees of freedom gave %v", err)
	}
	if _, err := ChiSquareUpperTail(1, -3); err == nil {
		t.Errorf("negative degrees of freedom were accepted")
	}
	if _, err := ChiSquareUpperTail(-1, 4); err == nil ||
		!strings.Contains(err.Error(), "cannot be negative") {
		t.Errorf("a negative statistic gave %v", err)
	}
}

func TestNormalQuantile(t *testing.T) {
	if got, err := NormalQuantile(0.5); err != nil || math.Abs(got) > 1e-9 {
		t.Fatalf("NormalQuantile(0.5)=%g err=%v, want 0", got, err)
	}
	cases := []struct {
		p    float64
		want float64
	}{
		{0.975, 1.959963985},
		{0.995, 2.575829304},
		{0.95, 1.644853627},
		{0.84134474606, 1.0},
		{0.99865010196, 3.0},
	}
	for _, c := range cases {
		got, err := NormalQuantile(c.p)
		if err != nil {
			t.Fatalf("NormalQuantile(%g): %v", c.p, err)
		}
		if math.Abs(got-c.want) > 5e-4 {
			t.Errorf("NormalQuantile(%g)=%.9g, want about %g", c.p, got, c.want)
		}
	}
	// The normal is symmetric, and the quantile rises with the probability.
	previous := math.Inf(-1)
	for p := 0.001; p < 0.999; p += 0.001 {
		got, err := NormalQuantile(p)
		if err != nil {
			t.Fatalf("NormalQuantile(%g): %v", p, err)
		}
		if got <= previous {
			t.Fatalf("NormalQuantile is not increasing at p=%g", p)
		}
		previous = got
		mirror, err := NormalQuantile(1 - p)
		if err != nil {
			t.Fatalf("NormalQuantile(%g): %v", 1-p, err)
		}
		if math.Abs(got+mirror) > 1e-6 {
			t.Fatalf("NormalQuantile(%g)=%g and NormalQuantile(%g)=%g are not mirrored",
				p, got, 1-p, mirror)
		}
	}
	for _, p := range []float64{0, 1, -0.1, 1.1} {
		if _, err := NormalQuantile(p); err == nil {
			t.Errorf("NormalQuantile(%g) was accepted", p)
		}
	}
}

func TestZFor(t *testing.T) {
	cases := []struct {
		confidence float64
		want       float64
	}{
		{0.90, 1.644853627},
		{0.95, 1.959963985},
		{0.99, 2.575829304},
	}
	for _, c := range cases {
		got, err := ZFor(c.confidence)
		if err != nil {
			t.Fatalf("ZFor(%g): %v", c.confidence, err)
		}
		if math.Abs(got-c.want) > 5e-4 {
			t.Errorf("ZFor(%g)=%.9g, want about %g", c.confidence, got, c.want)
		}
	}
	for _, confidence := range []float64{0, 1, -0.5, 2} {
		if _, err := ZFor(confidence); err == nil {
			t.Errorf("ZFor(%g) was accepted", confidence)
		}
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		p    float64
		want string
	}{
		{0.0004, "0.1%"},
		{0.005, "1%"},
		{0.03, "5%"},
		{0.08, "10% only"},
		{0.4, "not significant"},
		{math.NaN(), "no tail probability"},
	}
	for _, c := range cases {
		if got := Verdict(c.p); !strings.Contains(got, c.want) {
			t.Errorf("Verdict(%g)=%q, want it to mention %q", c.p, got, c.want)
		}
	}
	// The wording only ever gets weaker as the tail probability grows.
	order := []string{
		Verdict(0.0001), Verdict(0.005), Verdict(0.03), Verdict(0.08), Verdict(0.5),
	}
	for i := 1; i < len(order); i++ {
		if order[i] == order[i-1] {
			t.Fatalf("two different tail probabilities read the same: %q", order[i])
		}
	}
}
