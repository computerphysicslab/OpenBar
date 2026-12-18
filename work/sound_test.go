package main

import (
	"math"
	"testing"
)

// The generated alert beep starts and ends at zero, so it does not click,
// and stays well below full scale. No audio device is opened.
func TestAlertToneSamples(t *testing.T) {
	const rate = 44100
	samples := alertToneSamples(rate, 0.14)
	if len(samples) != int(rate*0.14) {
		t.Fatalf("%d samples, want %d", len(samples), int(rate*0.14))
	}
	if math.Abs(float64(samples[0])) > 1e-6 || math.Abs(float64(samples[len(samples)-1])) > 1e-6 {
		t.Fatalf("tone ends at %g and %g, want zero", samples[0], samples[len(samples)-1])
	}
	peak := 0.0
	for _, s := range samples {
		peak = max(peak, math.Abs(float64(s)))
	}
	if peak > 0.3 || peak < 0.2 {
		t.Fatalf("tone peak %g, want about 0.3", peak)
	}
}

// Old settings files without alertSound keep the sound on; an explicit
// false survives a reload.
func TestAlertSoundDefaultOnForLegacySettings(t *testing.T) {
	if !parseSettings([]byte("{}")).Chart.AlertSound {
		t.Fatal("legacy settings turned the alert sound off")
	}
	if parseSettings([]byte(`{"Chart":{"alertSound":false}}`)).Chart.AlertSound {
		t.Fatal("an explicit false did not survive a reload")
	}
}
