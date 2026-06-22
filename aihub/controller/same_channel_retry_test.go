package controller

import (
	"net/http"
	"testing"
)

// TestShouldSameChannelRetry verifies the error-classification that decides
// whether a failed relay is retried on the SAME channel (backoff) vs. falls
// over to a different channel (existing failover).
func TestShouldSameChannelRetry(t *testing.T) {
	cases := []struct {
		name string
		code int
		want bool
	}{
		// same-channel backoff: transient upstream pressure
		{"429 rate limit", http.StatusTooManyRequests, true},
		{"408 request timeout", http.StatusRequestTimeout, true},
		{"503 service unavailable", http.StatusServiceUnavailable, true},
		{"504 gateway timeout", http.StatusGatewayTimeout, true},
		// fall over to a different channel: persistent / request-level
		{"500 internal", http.StatusInternalServerError, false},
		{"502 bad gateway", http.StatusBadGateway, false},
		{"400 bad request", http.StatusBadRequest, false},
		{"401 unauthorized", http.StatusUnauthorized, false},
		{"403 forbidden", http.StatusForbidden, false},
		{"200 ok", http.StatusOK, false},
		{"0 zero", 0, false},
	}
	for _, c := range cases {
		if got := shouldSameChannelRetry(c.code); got != c.want {
			t.Errorf("shouldSameChannelRetry(%d %s)=%v, want %v", c.code, c.name, got, c.want)
		}
	}
}
