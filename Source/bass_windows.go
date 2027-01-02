package main

import (
	"fmt"
	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var mix struct {
	sync.Mutex
	until              time.Time
	ready              bool
	peak, bass, strike float64
}

func mixFrame(mode string) [4]float64 {
	p := float64(sourceLevel(mode == "system"))
	mix.Lock()
	defer mix.Unlock()
	if mode != "beat" {
		mix.until = time.Time{}
		return [4]float64{p}
	}
	mix.until = time.Now().Add(300 * time.Millisecond)
	if !mix.ready {
		return [4]float64{p}
	}
	result := [4]float64{mix.peak, mix.bass, 1, mix.strike}
	mix.peak, mix.bass, mix.strike = 0, 0, 0
	return result
}
func requestedMix() bool {
	mix.Lock()
	defer mix.Unlock()
	return time.Now().Before(mix.until)
}
func bassLoop() {
	for {
		time.Sleep(100 * time.Millisecond)
		if !requestedMix() && melodyCaptureTarget().Key == "" {
			continue
		}
		err := listenMix()
		mix.Lock()
		mix.ready = false
		mix.peak = 0
		mix.bass = 0
		mix.strike = 0
		mix.Unlock()
		if err != nil {
			fault("Бит и бас", "Не удалось прочитать системный выход", err)
			melodyAudioUnavailable()
			time.Sleep(4 * time.Second)
		}
	}
}
func listenMix() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, 0); err != nil {
		return err
	}
	defer ole.CoUninitialize()
	var en *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, 23, wca.IID_IMMDeviceEnumerator, &en); err != nil {
		return err
	}
	defer en.Release()
	var d *wca.IMMDevice
	if err := en.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &d); err != nil {
		return err
	}
	defer d.Release()
	var client *wca.IAudioClient
	hr, _, _ := syscall.SyscallN(d.VTable().Activate, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(wca.IID_IAudioClient)), 23, 0, uintptr(unsafe.Pointer(&client)))
	if hr != 0 || client == nil {
		return fmt.Errorf("Activate: %x", hr)
	}
	defer client.Release()
	var format *wca.WAVEFORMATEX
	if err := client.GetMixFormat(&format); err != nil {
		return err
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(format)))
	tag := format.WFormatTag
	if tag == 65534 && format.CbSize >= 22 {
		tag = *(*uint16)(unsafe.Add(unsafe.Pointer(format), 24))
	}
	channels, rate := int(format.NChannels), int(format.NSamplesPerSec)
	if tag != 3 || format.WBitsPerSample != 32 || channels < 1 || channels > 32 || int(format.NBlockAlign) != 4*channels || rate < 8000 || rate > 768000 {
		return fmt.Errorf("Unsupported mix format %d/%d", tag, format.WBitsPerSample)
	}
	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, wca.AUDCLNT_STREAMFLAGS_LOOPBACK, 1000000, 0, format, nil); err != nil {
		return err
	}
	var capture *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &capture); err != nil {
		return err
	}
	defer capture.Release()
	if err := client.Start(); err != nil {
		return err
	}
	defer client.Stop()
	var filter bassFilter
	var sampler melodySampler
	var ticket melodyTicket
	var nextCheck time.Time
	captureVisual := false
	for {
		if time.Now().After(nextCheck) {
			nextCheck = time.Now().Add(250 * time.Millisecond)
			captureVisual = requestedMix()
			newTicket := melodyCaptureTarget()
			if newTicket != ticket {
				clear(sampler.samples)
				sampler = melodySampler{}
				ticket = newTicket
				if ticket.Key != "" && rate >= melodyRate {
					sampler.reset(rate, channels)
				} else if ticket.Key != "" {
					melodyAudioUnavailable()
					ticket = melodyTicket{}
				}
			}
			if !captureVisual && ticket.Key == "" {
				break
			}
		}
		var size uint32
		if err := capture.GetNextPacketSize(&size); err != nil {
			return err
		}
		if size == 0 {
			time.Sleep(6 * time.Millisecond)
			continue
		}
		var data *byte
		var frames, flags uint32
		if err := capture.GetBuffer(&data, &frames, &flags, nil, nil); err != nil {
			return err
		}
		var peak, bass float64
		silent := flags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 || data == nil
		if frames <= uint32(rate) {
			var samples []float32
			if !silent {
				samples = unsafe.Slice((*float32)(unsafe.Pointer(data)), int(frames)*channels)
			}
			if captureVisual && !silent {
				peak, bass = filter.analyse(samples, channels, rate)
			} else {
				filter = bassFilter{}
			}
			if flags&1 != 0 && ticket.Key != "" && rate >= melodyRate { // discontinuity
				clear(sampler.samples)
				sampler.reset(rate, channels)
			}
			if ticket.Key != "" && rate >= melodyRate && sampler.feed(samples, int(frames), silent) {
				pcm := sampler.samples
				sampler.reset(rate, channels)
				go processMelodyWindow(ticket, pcm)
			}
		} else {
			filter = bassFilter{}
			// A discontinuity must not join unrelated audio intervals.
			clear(sampler.samples)
			if ticket.Key != "" && rate >= melodyRate {
				sampler.reset(rate, channels)
			}
		}
		if err := capture.ReleaseBuffer(frames); err != nil {
			return err
		}
		mix.Lock()
		mix.ready = true
		if filter.strike > mix.strike {
			mix.strike = filter.strike
		}
		if peak > mix.peak {
			mix.peak = peak
		}
		if bass > mix.bass {
			mix.bass = bass
		}
		mix.Unlock()
	}
	clear(sampler.samples)
	return nil
}
