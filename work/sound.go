package main

import "math"

// alertToneSamples is a short sine beep for a fired alert. The envelope
// fades both ends to zero so the sound starts and ends without a click.
// It is kept apart from the window so the shape can be tested without an
// audio device.
func alertToneSamples(rate int, seconds float64) []float32 {
	n := int(float64(rate) * seconds)
	out := make([]float32, n)
	rf := float64(rate)
	for i := range out {
		env := min(1.0, float64(i)/(rf*0.008), float64(n-1-i)/(rf*0.02))
		out[i] = float32(0.3 * env * math.Sin(2*math.Pi*880*float64(i)/rf))
	}
	return out
}
