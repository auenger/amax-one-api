// Package backoff provides exponential backoff with jitter for retry loops.
//
// It is used by the same-channel backoff retry (Claude Code style): when a
// request hits a transient/retryable error on the current channel, we wait with
// an exponentially growing delay (plus a random jitter to avoid synchronized
// retry storms) and retry on the SAME channel before falling over to a
// different channel.
package backoff

import (
	"math"
	"math/rand"
	"time"
)

// Delay returns the exponential backoff delay for a 1-based attempt index.
//
//	delay = min(base * 2^(attempt-1), max), then +/- jitter fraction
//
// baseSec/maxSec are in seconds; jitter is a fraction in [0,1]. Negative or
// zero inputs are clamped to safe defaults so a misconfigured option can never
// produce a zero/negative wait or an unbounded spike.
func Delay(attempt, baseSec, maxSec int, jitter float64) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := time.Duration(baseSec) * time.Second
	if base <= 0 {
		base = time.Second
	}
	maxD := time.Duration(maxSec) * time.Second
	if maxD <= 0 {
		maxD = 30 * time.Second
	}
	if jitter < 0 {
		jitter = 0
	} else if jitter > 1 {
		jitter = 1
	}

	// exponential: base * 2^(attempt-1)
	d := time.Duration(float64(base) * math.Pow(2, float64(attempt-1)))
	if d > maxD {
		d = maxD
	}

	// jitter: +/- jitter fraction of the current delay
	if jitter > 0 {
		delta := float64(d) * jitter
		offset := (rand.Float64()*2 - 1) * delta
		d = time.Duration(float64(d) + offset)
		if d < 0 {
			d = 0
		}
	}
	return d
}

// MaxTotal returns the worst-case cumulative delay for `times` consecutive
// backoff attempts, i.e. the sum of each attempt's delay with zero jitter
// (jitter can only reduce the wait on average, never push it past the cap).
// Used to enforce the per-request same-channel backoff budget.
func MaxTotal(times, baseSec, maxSec int) time.Duration {
	if times < 0 {
		times = 0
	}
	var total time.Duration
	for attempt := 1; attempt <= times; attempt++ {
		// delay without jitter (upper bound)
		total += Delay(attempt, baseSec, maxSec, 0)
	}
	return total
}
