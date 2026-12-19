package game

import (
	"fmt"
	"testing"
)

func BenchmarkStep(b *testing.B) {
	for _, n := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("%d_characters", n), func(b *testing.B) {
			w := NewWorld(42)
			for i := 0; i < n; i++ {
				spawn(b, w, fmt.Sprint(i)).Body.Auto = "wood"
			}
			base := save(b, w)
			b.ReportAllocs()
			for b.Loop() {
				if w.Tick == 1000 {
					b.StopTimer()
					w = restore(b, base)
					b.StartTimer()
				}
				w.Step()
			}
		})
	}
}
func BenchmarkProjection(b *testing.B) {
	w := NewWorld(42)
	e := spawn(b, w, "player")
	b.ReportAllocs()
	for b.Loop() {
		w.View(e.ID)
	}
}
func BenchmarkSave(b *testing.B) {
	w := NewWorld(42)
	for i := 0; i < 10; i++ {
		spawn(b, w, fmt.Sprint(i))
	}
	b.ReportAllocs()
	for b.Loop() {
		save(b, w)
	}
}
