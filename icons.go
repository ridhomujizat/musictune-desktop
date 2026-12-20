package main

import (
	"github.com/egoist/mygo/ui"
)

// Line icons for the app's controls, in the Lucide style: 24x24, drawn in
// the text color, so ui.Icon tints them with the surrounding text.
func svgIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconSearch      = svgIcon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.6-3.6"/>`)
	iconSettings    = svgIcon(`<path d="M20 7h-9"/><path d="M14 17H5"/><circle cx="17" cy="17" r="3"/><circle cx="7" cy="7" r="3"/>`)
	iconHistory     = svgIcon(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>`)
	iconHeart       = svgIcon(`<path d="M19.5 12.6 12 20l-7.5-7.4A5.2 5.2 0 0 1 12 6a5.2 5.2 0 0 1 7.5 6.6Z"/>`)
	iconHeartFilled = svgIcon(`<path fill="currentColor" stroke="none" d="M19.5 12.6 12 20l-7.5-7.4A5.2 5.2 0 0 1 12 6a5.2 5.2 0 0 1 7.5 6.6Z"/>`)
	iconPlay        = svgIcon(`<path fill="currentColor" stroke="none" d="M8 5.5v13a.6.6 0 0 0 .95.5l9.9-6.5a.6.6 0 0 0 0-1L8.95 5a.6.6 0 0 0-.95.5Z"/>`)
	iconPause       = svgIcon(`<rect fill="currentColor" stroke="none" x="6.5" y="5" width="4" height="14" rx="1.2"/><rect fill="currentColor" stroke="none" x="13.5" y="5" width="4" height="14" rx="1.2"/>`)
	iconPrev        = svgIcon(`<path fill="currentColor" stroke="none" d="M19 5.6v12.8a.6.6 0 0 1-.93.5l-9.4-6.4a.6.6 0 0 1 0-1l9.4-6.4a.6.6 0 0 1 .93.5Z"/><rect fill="currentColor" stroke="none" x="4.4" y="5" width="2.2" height="14" rx="1"/>`)
	iconNext        = svgIcon(`<path fill="currentColor" stroke="none" d="M5 5.6v12.8a.6.6 0 0 0 .93.5l9.4-6.4a.6.6 0 0 0 0-1L5.93 5.1a.6.6 0 0 0-.93.5Z"/><rect fill="currentColor" stroke="none" x="17.4" y="5" width="2.2" height="14" rx="1"/>`)
	iconShuffle     = svgIcon(`<path d="M2.5 17.5h1.6c1.4 0 2.7-.7 3.5-1.8l5.8-8.4c.8-1.1 2.1-1.8 3.5-1.8h4.6"/><path d="m18.5 2.5 3.5 3-3.5 3"/><path d="M2.5 6.5h1.9c1.5 0 2.9.8 3.7 2.2"/><path d="M21.5 17.5h-4.6c-1.4 0-2.7-.7-3.5-1.8l-.5-.7"/><path d="m18.5 14.5 3.5 3-3.5 3"/>`)
	iconRepeat      = svgIcon(`<path d="m17 2.5 3.5 3.5-3.5 3.5"/><path d="M3.5 11.5V11a4 4 0 0 1 4-4h13"/><path d="m7 21.5-3.5-3.5L7 14.5"/><path d="M20.5 12.5v.5a4 4 0 0 1-4 4h-13"/>`)
	iconRepeatOne   = svgIcon(`<path d="m17 2.5 3.5 3.5-3.5 3.5"/><path d="M3.5 11.5V11a4 4 0 0 1 4-4h13"/><path d="m7 21.5-3.5-3.5L7 14.5"/><path d="M20.5 12.5v.5a4 4 0 0 1-4 4h-13"/><path d="M11.5 10.5h1v4"/>`)
	iconPlus        = svgIcon(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconClose       = svgIcon(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	iconBack        = svgIcon(`<path d="m12 19-7-7 7-7"/><path d="M19 12H5"/>`)
	iconMic         = svgIcon(`<path d="M12 2.5a3 3 0 0 0-3 3v6.5a3 3 0 0 0 6 0V5.5a3 3 0 0 0-3-3Z"/><path d="M19 11.5v1a7 7 0 0 1-14 0v-1"/><path d="M12 19.5V22"/>`)
	iconQueue       = svgIcon(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><path d="M3 6h.01"/><path d="M3 12h.01"/><path d="M3 18h.01"/>`)
	iconVolume      = svgIcon(`<path d="M11 5 6 9H2.5v6H6l5 4V5Z"/><path d="M15.5 8.6a5 5 0 0 1 0 6.8"/><path d="M18.6 5.8a8.5 8.5 0 0 1 0 12.4"/>`)
	iconCompass     = svgIcon(`<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2.1 4.9-4.9 2.1 2.1-4.9 4.9-2.1Z"/>`)
	iconLibrary     = svgIcon(`<path d="M4 5v14"/><path d="M8 5v14"/><path d="m11.5 5.6 7.2 13a1 1 0 0 1-.4 1.3l-1.4.8a1 1 0 0 1-1.3-.4L8.4 7.3a1 1 0 0 1 .4-1.3l1.4-.8a1 1 0 0 1 1.3.4Z"/>`)
	iconChart       = svgIcon(`<path d="M4 20V10"/><path d="M10 20V4"/><path d="M16 20v-7"/><path d="M22 20H2"/>`)
	iconSparkles    = svgIcon(`<path d="m12 3 1.9 4.6L18.5 9.5 13.9 11.4 12 16l-1.9-4.6L5.5 9.5l4.6-1.9L12 3Z"/><path d="m19 15 .9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15Z"/>`)
	iconStats       = svgIcon(`<path d="M3 3v18h18"/><path d="m7 14 4-4 3 3 5-6"/>`)
	iconMusic       = svgIcon(`<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>`)
	iconExpand      = svgIcon(`<path d="M15 3h6v6"/><path d="m21 3-7 7"/><path d="M9 21H3v-6"/><path d="m3 21 7-7"/>`)
	iconVolumeMute  = svgIcon(`<path d="M11 5 6 9H2.5v6H6l5 4V5Z"/><path d="m22 9-6 6"/><path d="m16 9 6 6"/>`)
	iconHome        = svgIcon(`<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V20a1 1 0 0 0 1 1h4.5v-6h3v6H18a1 1 0 0 0 1-1V9.5"/>`)
	iconChevron     = svgIcon(`<path d="m9 18 6-6-6-6"/>`)
	iconDisc        = svgIcon(`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.5"/>`)
)
