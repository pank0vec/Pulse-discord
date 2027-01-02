package main

import "math"

// Envelope and onset detector. Fixed-size analysis windows keep thresholds
// independent of WASAPI packet sizes and the WebView frame rate.
type bassFilter struct {
	dc, low, band, mid        float64
	slow, fast, bass, strike  float64
	power, previous, baseline [3]float64
	count, cooldown           int
}

func (f *bassFilter) analyse(samples []float32, channels, rate int) (float64, float64) {
	a := 1 - math.Exp(-2*math.Pi*155/float64(rate))
	h := 1 - math.Exp(-2*math.Pi*28/float64(rate))
	m := 1 - math.Exp(-2*math.Pi*1900/float64(rate))
	peak := 0.
	f.strike = 0
	for i := 0; i+channels <= len(samples); i += channels {
		x := float64(samples[i])
		if channels > 1 {
			x = (x + float64(samples[i+1])) * .5
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			x = 0
		}
		peak = math.Max(peak, math.Abs(x))
		f.dc += h * (x - f.dc)
		f.low += a * (x - f.dc - f.low)
		f.band += a * (f.low - f.band)
		f.mid += m * (x - f.mid)
		for j, v := range [3]float64{f.band, f.mid - f.low, x - f.mid} {
			f.power[j] += v * v
		}
		f.count++
		if f.count >= rate/100 {
			f.finishWindow()
		}
	}
	return math.Min(1, peak), f.bass
}
func (f *bassFilter) finishWindow() {
	var flux float64
	for i, energy := range f.power {
		v := math.Sqrt(energy / float64(f.count))
		if i == 0 {
			f.fast += .42 * (v - f.fast)
			f.slow += .018 * (v - f.slow)
			f.bass = math.Min(1, f.fast/(.035+1.6*f.slow))
		}
		// Reject a sustained note even when the RMS fluctuates across short windows.
		rise := v - math.Max(f.previous[i]*1.18, f.baseline[i]*1.38)
		flux += math.Max(0, rise) / (.018 + f.baseline[i]) * [3]float64{1, .58, .38}[i]
		f.previous[i] = math.Max(v, f.previous[i]*.78)
		f.baseline[i] += .046 * (v - f.baseline[i])
	}
	f.power = [3]float64{}
	f.count = 0
	if f.cooldown > 0 {
		f.cooldown--
	}
	if flux > .34 && f.cooldown == 0 {
		f.strike = math.Min(1, .38+.56*flux)
		f.cooldown = 14
	}
}
