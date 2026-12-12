package main

import (
	"fmt"
	"sort"
	"time"
)

func p95(values []time.Duration) time.Duration {
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return values[(95*len(values)+99)/100-1]
}

func latencyGate(name string, values []time.Duration, expected int, limit time.Duration) error {
	if len(values) != expected {
		return fmt.Errorf("%s samples=%d want=%d", name, len(values), expected)
	}
	p := p95(values)
	fmt.Printf("%s samples=%d p95_ms=%.3f limit_ms=%d\n", name, len(values), float64(p)/float64(time.Millisecond), limit.Milliseconds())
	if p >= limit {
		return fmt.Errorf("%s p95 threshold exceeded", name)
	}
	return nil
}
