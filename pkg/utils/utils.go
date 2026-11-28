package utils

import (
	"crypto/rand"
	"math"
	"math/big"
	"time"
)

func RandomInt(min, max int) int {
	if max <= min {
		return min
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	return min + int(n.Int64())
}

func RandomFloat(min, max float64) float64 {
	if max <= min {
		return min
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1<<53))
	return min + float64(n.Int64())/float64(1<<53)*(max-min)
}

func GaussianRandom(mean, stdDev float64) float64 {
	// Box-Muller transform
	u1 := RandomFloat(0, 1)
	u2 := RandomFloat(0, 1)
	z0 := math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
	return mean + z0*stdDev
}

func ClampFloat(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func ClampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func RandomDuration(minSec, maxSec int) time.Duration {
	sec := RandomInt(minSec, maxSec)
	return time.Duration(sec) * time.Second
}

func RandomDurationMs(minMs, maxMs int) time.Duration {
	ms := RandomInt(minMs, maxMs)
	return time.Duration(ms) * time.Millisecond
}

func GaussianDurationMs(minMs, maxMs int) time.Duration {
	mean := float64(minMs+maxMs) / 2
	stdDev := float64(maxMs-minMs) / 6 // 99.7% within range
	ms := GaussianRandom(mean, stdDev)
	ms = ClampFloat(ms, float64(minMs), float64(maxMs))
	return time.Duration(ms) * time.Millisecond
}

func RandomChoice[T any](items []T) T {
	if len(items) == 0 {
		var zero T
		return zero
	}
	return items[RandomInt(0, len(items)-1)]
}

func Shuffle[T any](items []T) {
	for i := len(items) - 1; i > 0; i-- {
		j := RandomInt(0, i)
		items[i], items[j] = items[j], items[i]
	}
}

type Point struct {
	X, Y float64
}

func BezierPoint(p0, p1, p2, p3 Point, t float64) Point {
	mt := 1 - t
	mt2 := mt * mt
	mt3 := mt2 * mt
	t2 := t * t
	t3 := t2 * t
	
	return Point{
		X: mt3*p0.X + 3*mt2*t*p1.X + 3*mt*t2*p2.X + t3*p3.X,
		Y: mt3*p0.Y + 3*mt2*t*p1.Y + 3*mt*t2*p2.Y + t3*p3.Y,
	}
}

func GenerateBezierPath(start, end Point, steps int) []Point {
	if steps < 2 {
		return []Point{start, end}
	}
	
	// Generate control points with some randomness
	ctrl1 := Point{
		X: start.X + RandomFloat(-100, 100),
		Y: start.Y + RandomFloat(-100, 100),
	}
	ctrl2 := Point{
		X: end.X + RandomFloat(-100, 100),
		Y: end.Y + RandomFloat(-100, 100),
	}
	
	path := make([]Point, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		path[i] = BezierPoint(start, ctrl1, ctrl2, end, t)
	}
	return path
}

func RandomViewportSize() (int, int) {
	viewports := []struct{ w, h int }{
		{1366, 768}, {1920, 1080}, {1440, 900}, {1536, 864}, {1280, 720},
	}
	v := viewports[RandomInt(0, len(viewports)-1)]
	return v.w, v.h
}

func SleepWithContext(ctx interface{ Done() <-chan struct{} }, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func Deduplicate(items []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}