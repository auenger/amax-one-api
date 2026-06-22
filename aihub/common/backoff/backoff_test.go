package backoff

import (
	"testing"
	"time"
)

func TestDelay_Exponential(t *testing.T) {
	// base=1s, max=30s, no jitter → pure exponential: base*2^(attempt-1)
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 1 * time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{4, 8 * time.Second},
		{5, 16 * time.Second},
	}
	for _, c := range cases {
		if got := Delay(c.attempt, 1, 30, 0); got != c.want {
			t.Errorf("Delay(%d,1,30,0)=%v, want %v", c.attempt, got, c.want)
		}
	}
}

func TestDelay_CappedAtMax(t *testing.T) {
	// 1*2^9 = 512s, capped at max=30s
	if got := Delay(10, 1, 30, 0); got != 30*time.Second {
		t.Errorf("Delay(10,1,30,0)=%v, want 30s (capped)", got)
	}
}

func TestDelay_JitterWithinBounds(t *testing.T) {
	// attempt=1 → base=10s; ±30% jitter → [7s, 13s]
	const base, maxD, jitter = 10, 100, 0.3
	lo := time.Duration(float64(base)*(1-jitter)) * time.Second
	hi := time.Duration(float64(base)*(1+jitter)) * time.Second
	for i := 0; i < 200; i++ {
		got := Delay(1, base, maxD, jitter)
		if got < lo || got > hi {
			t.Fatalf("Delay jitter %v out of [%v,%v]", got, lo, hi)
		}
	}
}

func TestDelay_DefaultsOnBadInput(t *testing.T) {
	// zero base/max → defaults (base=1s, max=30s); negative jitter → clamped to 0
	if got := Delay(1, 0, 0, -1); got != 1*time.Second {
		t.Errorf("Delay(1,0,0,-1)=%v, want 1s (defaults, no jitter)", got)
	}
	// attempt < 1 → treated as 1
	if got := Delay(0, 1, 30, 0); got != 1*time.Second {
		t.Errorf("Delay(0,1,30,0)=%v, want 1s (attempt clamped to 1)", got)
	}
	// jitter > 1 → clamped to 1, still produces a valid (non-negative) delay
	if got := Delay(1, 1, 30, 5); got < 0 {
		t.Errorf("Delay with jitter>1 should be non-negative, got %v", got)
	}
}

func TestMaxTotal(t *testing.T) {
	// times=3, base=1, max=30, no jitter → 1+2+4 = 7s
	if got := MaxTotal(3, 1, 30); got != 7*time.Second {
		t.Errorf("MaxTotal(3,1,30)=%v, want 7s", got)
	}
	// capped series stays finite and positive
	if got := MaxTotal(10, 1, 30); got <= 0 {
		t.Errorf("MaxTotal should be positive, got %v", got)
	}
	// negative times → 0
	if got := MaxTotal(-1, 1, 30); got != 0 {
		t.Errorf("MaxTotal(-1,1,30)=%v, want 0", got)
	}
}
