package sim

import "math"

// RingSpawns returns n positions evenly spaced around a circle of the given
// radius, centered on the arena origin. With a single player it spawns at the
// center. This keeps starts symmetric and deterministic.
func RingSpawns(n int, radius float64) []Vec2 {
	if n <= 0 {
		return nil
	}
	if n == 1 {
		return []Vec2{{X: 0, Y: 0}}
	}
	out := make([]Vec2, n)
	for i := 0; i < n; i++ {
		theta := 2 * math.Pi * float64(i) / float64(n)
		out[i] = Vec2{X: radius * math.Cos(theta), Y: radius * math.Sin(theta)}
	}
	return out
}
