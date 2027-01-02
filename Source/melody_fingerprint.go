package main

// Acoustic landmark matcher. Only one-way integer landmark hashes are kept;
// decoded PCM and spectra are transient. No melody, notes or recording is
// exported. This is independent of the title search.
import (
	"math"
	"math/cmplx"
	"sort"
)

const (
	melodyRate      = 11025
	melodySeconds   = 10
	melodyWindow    = 2048
	melodyHop       = 512
	melodyMaxHashes = 2200
)

type acousticPeak struct {
	bin   int
	power float64
}
type acousticAnalysis struct {
	Hashes      []uint64
	Active      float64
	Polyphonic  float64
	Stable      float64
	Rhythm      float64
	LikelyMusic bool
}

// Downsample the Windows mix using an integrating low-pass box filter.
// State is carried over WASAPI packets, including fractional sample rates.
type melodySampler struct {
	rate, channels int
	phase          int
	sum            float64
	count          int
	samples        []float32
}

func (s *melodySampler) reset(rate, channels int) {
	*s = melodySampler{rate: rate, channels: channels, samples: make([]float32, 0, melodyRate*melodySeconds)}
}
func (s *melodySampler) feed(input []float32, frames int, silent bool) bool {
	if s.rate < melodyRate || s.channels < 1 {
		return false
	}
	for i := 0; i < frames && len(s.samples) < cap(s.samples); i++ {
		x := 0.
		if !silent && (i+1)*s.channels <= len(input) {
			x = float64(input[i*s.channels])
			if s.channels > 1 {
				x = (x + float64(input[i*s.channels+1])) * .5
			}
			if math.IsNaN(x) || math.IsInf(x, 0) {
				x = 0
			}
		}
		s.sum += math.Max(-1, math.Min(1, x))
		s.count++
		s.phase += melodyRate
		if s.phase >= s.rate {
			s.phase -= s.rate
			s.samples = append(s.samples, float32(s.sum/float64(s.count)))
			s.sum = 0
			s.count = 0
		}
	}
	return len(s.samples) == melodyRate*melodySeconds
}
func fftInPlace(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for j&bit != 0 {
			j ^= bit
			bit >>= 1
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for width := 2; width <= n; width *= 2 {
		step := cmplx.Rect(1, -2*math.Pi/float64(width))
		for start := 0; start < n; start += width {
			w := complex(1., 0.)
			for j := 0; j < width/2; j++ {
				a, b := x[start+j], w*x[start+j+width/2]
				x[start+j], x[start+j+width/2] = a+b, a-b
				w *= step
			}
		}
	}
}

// A one-way mix of frequency landmarks and their separation in time.
// The stored value does not contain a waveform or individual note sequence.
func landmarkHash(a, b int, dt int) uint32 {
	x := uint32(a) | uint32(b)<<10 | uint32(dt)<<20
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}
func packLandmark(h uint32, frame int) uint64 { return uint64(h)<<16 | uint64(frame&65535) }
func hashOf(v uint64) uint32                  { return uint32(v >> 16) }
func timeOf(v uint64) int                     { return int(v & 65535) }

func analyseAcoustic(pcm []float32) acousticAnalysis {
	if len(pcm) < melodyRate*7 || len(pcm) > melodyRate*melodySeconds {
		return acousticAnalysis{}
	}
	frames := 1 + (len(pcm)-melodyWindow)/melodyHop
	peaks := make([][]acousticPeak, frames)
	envelope := make([]float64, frames)
	win := make([]float64, melodyWindow)
	for i := range win {
		win[i] = .5 - .5*math.Cos(2*math.Pi*float64(i)/float64(melodyWindow-1))
	}
	x := make([]complex128, melodyWindow)
	mag := make([]float64, melodyWindow/2)
	var active, poly, stable int
	var previous []acousticPeak
	for f := 0; f < frames; f++ {
		slice := pcm[f*melodyHop : f*melodyHop+melodyWindow]
		var sum, mean float64
		for _, v := range slice {
			mean += float64(v)
		}
		mean /= float64(len(slice))
		for i, v := range slice {
			q := float64(v) - mean
			sum += q * q
			x[i] = complex(q*win[i], 0)
		}
		rms := math.Sqrt(sum / float64(len(slice)))
		envelope[f] = math.Log1p(rms * 100)
		if rms < .0008 || math.IsNaN(rms) {
			previous = nil
			continue
		}
		active++
		fftInPlace(x)
		maxP, total := 0., 0.
		lo, hi := 14, min(len(mag)-2, 800)
		for i := lo - 1; i <= hi+1; i++ {
			v := real(x[i])*real(x[i]) + imag(x[i])*imag(x[i])
			mag[i] = v
			if i >= lo && i <= hi {
				total += v
				maxP = math.Max(maxP, v)
			}
		}
		if total == 0 {
			previous = nil
			continue
		}
		var p []acousticPeak
		for i := lo; i <= hi; i++ {
			if mag[i] > mag[i-1] && mag[i] >= mag[i+1] && mag[i] > maxP*.018 {
				p = append(p, acousticPeak{i, mag[i]})
			}
		}
		sort.Slice(p, func(i, j int) bool { return p[i].power > p[j].power })
		if len(p) > 8 {
			p = p[:8]
		}
		if len(p) < 2 {
			previous = nil
			continue
		}
		var peakEnergy float64
		for _, v := range p {
			peakEnergy += v.power
		}
		// Tone concentration plus simultaneous pitch peaks. Reject frames
		// largely explained by a single harmonic comb (typical voiced speech).
		single := 0.
		for fundamental := 10.; fundamental <= 85; fundamental += .5 {
			var e float64
			for _, v := range p {
				harm := math.Round(float64(v.bin) / fundamental)
				if harm >= 1 && harm <= 16 && math.Abs(float64(v.bin)-harm*fundamental) <= 1.25 {
					e += v.power
				}
			}
			single = math.Max(single, e/peakEnergy)
		}
		if len(p) >= 4 && peakEnergy/total > .36 && single < .84 {
			poly++
		}
		shared := 0
		for _, v := range p {
			for _, old := range previous {
				if abs(v.bin-old.bin) <= 1 {
					shared++
					break
				}
			}
		}
		if shared >= 3 && peakEnergy/total > .36 {
			stable++
		}
		previous = p
		// Limit to prominent peaks, spread across the spectrum.
		var keep []acousticPeak
		for _, v := range p {
			near := false
			for _, old := range keep {
				if abs(v.bin-old.bin) <= 3 {
					near = true
					break
				}
			}
			if !near {
				keep = append(keep, v)
			}
			if len(keep) == 4 {
				break
			}
		}
		peaks[f] = keep
	}
	// Rhythm is measured as autocorrelation of positive envelope changes.
	// Silence/constant tones cannot produce a positive rhythm correlation.
	onset := make([]float64, frames)
	var mean float64
	for i := 1; i < frames; i++ {
		onset[i] = math.Max(0, envelope[i]-envelope[i-1])
		mean += onset[i]
	}
	mean /= float64(frames)
	var rhythm float64
	for lag := 7; lag <= 26; lag++ {
		var cross, e1, e2 float64
		for i := lag; i < frames; i++ {
			a, b := onset[i]-mean, onset[i-lag]-mean
			cross += a * b
			e1 += a * a
			e2 += b * b
		}
		if e1*e2 > 1e-5 {
			rhythm = math.Max(rhythm, cross/math.Sqrt(e1*e2))
		}
	}
	ana := acousticAnalysis{Active: float64(active) / float64(frames), Polyphonic: float64(poly) / float64(frames), Stable: float64(stable) / float64(frames), Rhythm: rhythm}
	// This is a conservative music-likeness heuristic, not a speech model.
	ana.LikelyMusic = ana.Active >= .85 && ana.Polyphonic >= .48 && ana.Stable >= .48 && (ana.Rhythm >= .12 || ana.Polyphonic >= .72 && ana.Stable >= .72)
	// Compare relative landmark timing rather than absolute sample position.
	for i := 0; i < frames; i += 2 {
		for _, a := range peaks[i][:min(3, len(peaks[i]))] {
			for _, dt := range []int{5, 11, 19} {
				if i+dt >= frames {
					continue
				}
				for _, b := range peaks[i+dt][:min(2, len(peaks[i+dt]))] {
					if len(ana.Hashes) < melodyMaxHashes {
						ana.Hashes = append(ana.Hashes, packLandmark(landmarkHash((a.bin+1)/2, (b.bin+1)/2, dt), i))
					}
				}
			}
		}
	}
	return ana
}

// Offset voting: a true match has a coherent time shift AND many distinct
// anchor points. Repeated stationary tones and hash collisions cannot win.
type fingerprintMatch struct {
	Votes, Anchors, Span int
	Score                float64
}

func compareLandmarks(query, reference []uint64) fingerprintMatch {
	if len(query) < 100 || len(reference) < 100 {
		return fingerprintMatch{}
	}
	ref := make(map[uint32][]int)
	for _, v := range reference {
		k := hashOf(v)
		if len(ref[k]) <= 10 {
			ref[k] = append(ref[k], timeOf(v))
		}
	}
	hist := map[int]int{}
	for _, q := range query {
		times := ref[hashOf(q)]
		if len(times) > 10 {
			continue
		}
		for _, t := range times {
			hist[t-timeOf(q)]++
		}
	}
	bestOffset, bestVotes := 0, 0
	for offset, v := range hist {
		v += hist[offset-2] + hist[offset-1] + hist[offset+1] + hist[offset+2]
		if v > bestVotes {
			bestOffset, bestVotes = offset, v
		}
	}
	if bestVotes < 45 {
		return fingerprintMatch{}
	}
	anchors := map[int]bool{}
	distinct := map[uint32]bool{}
	minT, maxT := 100000, 0
	for _, q := range query {
		h, at := hashOf(q), timeOf(q)
		times := ref[h]
		if len(times) > 10 {
			continue
		}
		for _, t := range times {
			if abs(t-at-bestOffset) <= 2 {
				anchors[at] = true
				distinct[h] = true
				minT = min(minT, at)
				maxT = max(maxT, at)
				break
			}
		}
	}
	score := float64(len(distinct)) / float64(min(len(query), len(reference)))
	return fingerprintMatch{Votes: len(distinct), Anchors: len(anchors), Span: maxT - minT, Score: score}
}
func (m fingerprintMatch) reliable() bool {
	return m.Votes >= 45 && m.Anchors >= 22 && m.Span >= 65 && m.Score >= .035
}
