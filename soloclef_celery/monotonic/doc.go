// Package monotonic reads CLOCK_MONOTONIC.
//
// It is the clock the soloclef.enqueued_at_ns header is in, so a producer
// stamps with it and a consumer measures queue wait against it. The API and
// the worker both need it for exactly that reason: one stamps, the other
// subtracts, and a stamp from any other clock would be reported as a
// measurement. The host's clock is shared by every container on it, so a
// stamp taken in one process is comparable in another.
package monotonic
