package main

const minimumWindowWidth = 900
const minimumWindowHeight = 620

func minimumTrack(dpi int, frameWidth, frameHeight, workWidth, workHeight int) (int, int) {
	if dpi <= 0 {
		dpi = 96
	}
	w := (minimumWindowWidth*dpi+95)/96 + frameWidth
	h := (minimumWindowHeight*dpi+95)/96 + frameHeight
	if workWidth > 0 && w > workWidth {
		w = workWidth
	}
	if workHeight > 0 && h > workHeight {
		h = workHeight
	}
	return w, h
}

// fitWindowRect keeps a normal window inside the monitor's usable work area.
// Negative monitor origins (multi-monitor layouts) are valid.
func fitWindowRect(x, y, width, height, left, top, right, bottom int) (int, int, int, int) {
	if right <= left || bottom <= top || width <= 0 || height <= 0 {
		return x, y, width, height
	}
	width = min(width, right-left)
	height = min(height, bottom-top)
	x = max(left, min(x, right-width))
	y = max(top, min(y, bottom-height))
	return x, y, width, height
}
