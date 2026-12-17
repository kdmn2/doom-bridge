package config

// The window was designed at this scale for the Steam Deck's 1280x800 screen.
const (
	baseScale           = 1.25
	baseWidth           = 1280
	baseHeight          = 800
	minScale, maxScale  = 1.0, 3.0
	minPercent, maxPerc = 50, 200
)

// UIScale returns the factor the window's sizes are multiplied by for a window of the given size
// (in device-independent units). percent is the player's own adjustment; 0 means none.
func UIScale(width, height float32, percent int) float32 {
	s := baseScale * min(width/baseWidth, height/baseHeight)
	s = min(max(s, minScale), maxScale)
	if percent > 0 {
		s *= float32(min(max(percent, minPercent), maxPerc)) / 100
	}
	return s
}
