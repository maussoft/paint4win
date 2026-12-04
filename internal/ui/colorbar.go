//go:build windows

package ui

// The bar under the picture: the two colours that are drawn with, the
// colours to choose them from, and at the right where the mouse is, how
// large the picture is and how large it shows.

import (
	"fmt"
	"image/color"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// swatches lists the colours to choose from, in two rows of ten: the
// upper row and then the lower one.
var swatches = [20]struct {
	name string
	c    color.RGBA
}{
	{"Black", color.RGBA{0x00, 0x00, 0x00, 0xFF}},
	{"Gray", color.RGBA{0x7F, 0x7F, 0x7F, 0xFF}},
	{"Dark red", color.RGBA{0x88, 0x00, 0x15, 0xFF}},
	{"Red", color.RGBA{0xED, 0x1C, 0x24, 0xFF}},
	{"Orange", color.RGBA{0xFF, 0x7F, 0x27, 0xFF}},
	{"Yellow", color.RGBA{0xFF, 0xF2, 0x00, 0xFF}},
	{"Green", color.RGBA{0x22, 0xB1, 0x4C, 0xFF}},
	{"Light blue", color.RGBA{0x00, 0xA2, 0xE8, 0xFF}},
	{"Blue", color.RGBA{0x3F, 0x48, 0xCC, 0xFF}},
	{"Purple", color.RGBA{0xA3, 0x49, 0xA4, 0xFF}},

	{"White", color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}},
	{"Light gray", color.RGBA{0xC3, 0xC3, 0xC3, 0xFF}},
	{"Brown", color.RGBA{0xB9, 0x7A, 0x57, 0xFF}},
	{"Pink", color.RGBA{0xFF, 0xAE, 0xC9, 0xFF}},
	{"Gold", color.RGBA{0xFF, 0xC9, 0x0E, 0xFF}},
	{"Light yellow", color.RGBA{0xEF, 0xE4, 0xB0, 0xFF}},
	{"Lime", color.RGBA{0xB5, 0xE6, 0x1D, 0xFF}},
	{"Pale blue", color.RGBA{0x99, 0xD9, 0xEA, 0xFF}},
	{"Blue gray", color.RGBA{0x70, 0x92, 0xBE, 0xFF}},
	{"Lavender", color.RGBA{0xC8, 0xBF, 0xE7, 0xFF}},
}

// The parts of the bar that the mouse can be on, after the colours to
// choose from.
const (
	partColor1 = len(swatches) + iota
	partColor2
	partMore
	partNone = -1
)

// ColorBar is the window with the colours.
type ColorBar struct {
	app *App
	ctl *ui.Control

	parts [partMore + 1]win.RECT // where the parts are
	width int32                  // of all of them together
	hot   int                    // the part under the mouse
	held  int                    // the part that the mouse is held down on

	tooltip win.HWND
	tips    [][]uint16
}

func newColorBar(parent ui.Parent, app *App) *ColorBar {
	cb := &ColorBar{app: app, hot: partNone, held: partNone}
	cb.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("paint4win.colors").
		ClassBrush(win.HBRUSH(0)).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_CLIPSIBLINGS).
		ExStyle(co.WS_EX_LEFT).
		Size(400, 48))
	cb.events()
	return cb
}

func (cb *ColorBar) Hwnd() win.HWND { return cb.ctl.Hwnd() }

// Height is the height of the bar.
func (cb *ColorBar) Height() int32 { return cb.app.px(49) }

// Width is the width that the bar needs: the colours, and room to tell
// how large the picture is.
func (cb *ColorBar) Width() int32 { return cb.width + cb.app.px(160) }

// Layout places the parts. They change with the scale of the screen.
func (cb *ColorBar) Layout() {
	h := cb.Hwnd()
	if h == 0 {
		return
	}
	a := cb.app
	// The colours that are drawn with: colour 1 in front, at the left top,
	// and colour 2 behind it.
	box, shift := a.px(24), a.px(12)
	x, top := a.px(8), 1+(cb.Height()-1-box-shift)/2
	cb.parts[partColor1] = win.RECT{Left: x, Top: top, Right: x + box, Bottom: top + box}
	cb.parts[partColor2] = win.RECT{Left: x + shift, Top: top + shift, Right: x + shift + box, Bottom: top + shift + box}
	x += box + shift + a.px(10)
	// The colours to choose from.
	size, gap := a.px(18), a.px(2)
	top = 1 + (cb.Height()-1-2*size-gap)/2
	for i := range swatches {
		left, y := x+int32(i%10)*(size+gap), top+int32(i/10)*(size+gap)
		cb.parts[i] = win.RECT{Left: left, Top: y, Right: left + size, Bottom: y + size}
	}
	x += 10*(size+gap) + a.px(6)
	// The button for all other colours.
	button := a.px(32)
	top = 1 + (cb.Height()-1-button)/2
	cb.parts[partMore] = win.RECT{Left: x, Top: top, Right: x + button, Bottom: top + button}
	cb.width = x + button + a.px(8)

	tips := []tip{
		{"Color 1: of lines and of text. Click to make another color.", cb.parts[partColor1]},
		{"Color 2: of the inside of shapes and of the eraser. Click to make another color.", cb.parts[partColor2]},
		{"Edit colors: click for color 1, right-click for color 2", cb.parts[partMore]},
	}
	// The part of colour 2 that shows is not under colour 1.
	tips[1].rect.Left = cb.parts[partColor1].Right
	for i, s := range swatches {
		tips = append(tips, tip{s.name, cb.parts[i]})
	}
	cb.tips = setTips(cb.tooltip, h, cb.tips, tips)
	invalidate(h)
}

// hit is the part at a place, partNone for none.
func (cb *ColorBar) hit(pt win.POINT) int {
	if inRect(cb.parts[partColor1], pt) { // it lies on colour 2
		return partColor1
	}
	for i, rc := range cb.parts {
		if inRect(rc, pt) {
			return i
		}
	}
	return partNone
}

// status paints anew what the bar tells at the right.
func (cb *ColorBar) status() {
	h := cb.Hwnd()
	if h == 0 {
		return
	}
	rc, _ := h.GetClientRect()
	rc.Left = min(cb.width, rc.Right)
	invalidateRect(h, rc)
}

func (cb *ColorBar) events() {
	on := cb.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		cb.tooltip = newTooltip(cb.Hwnd())
		return 0
	})
	on.WmSize(func(_ ui.WmSize) { invalidate(cb.Hwnd()) })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(cb.paint)
	on.WmMouseMove(func(p ui.WmMouse) {
		if part := cb.hit(mousePos(p.Raw.LParam)); part != cb.hot {
			cb.hot = part
			invalidate(cb.Hwnd())
		}
		trackLeave(cb.Hwnd())
	})
	on.Wm(co.WM_MOUSELEAVE, func(_ ui.Wm) uintptr {
		if cb.hot != partNone {
			cb.hot = partNone
			invalidate(cb.Hwnd())
		}
		return 0
	})
	down := func(p ui.WmMouse) {
		if cb.held = cb.hit(mousePos(p.Raw.LParam)); cb.held != partNone {
			procSetCapture.Call(uintptr(cb.Hwnd()))
			invalidate(cb.Hwnd())
		}
	}
	// The left button is for colour 1 and the right one for colour 2.
	up := func(number int) func(p ui.WmMouse) {
		return func(p ui.WmMouse) {
			part := cb.held
			if part == partNone {
				return
			}
			cb.held = partNone
			procReleaseCapture.Call()
			invalidate(cb.Hwnd())
			if cb.hit(mousePos(p.Raw.LParam)) != part {
				return
			}
			a := cb.app
			switch part {
			case partColor1:
				a.editColor(1)
			case partColor2:
				a.editColor(2)
			case partMore:
				a.editColor(number)
			default:
				a.setColor(number, swatches[part].c)
			}
		}
	}
	on.WmLButtonDown(down)
	on.WmLButtonDblClk(down) // the second of two fast clicks
	on.WmRButtonDown(down)
	on.WmRButtonDblClk(down)
	on.WmLButtonUp(up(1))
	on.WmRButtonUp(up(2))
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) {
		if cb.held != partNone {
			cb.held = partNone
			invalidate(cb.Hwnd())
		}
	})
}

// swatch paints a box of a colour, with a line around it that shows on
// the bar and a white one within it, so that the colour of the bar itself
// is a box as well.
func swatch(hdc uintptr, rc win.RECT, c color.RGBA, line uint32) {
	fillRect(hdc, &rc, colorRef(c.R, c.G, c.B))
	frame(hdc, rc, 1, line)
	frame(hdc, inflate(rc, -1), 1, 0x00FFFFFF)
}

func (cb *ColorBar) paint() {
	h := cb.Hwnd()
	var ps win.PAINTSTRUCT
	hdcW, err := h.BeginPaint(&ps)
	if err != nil {
		return
	}
	defer h.EndPaint(&ps)
	a := cb.app
	rc, _ := h.GetClientRect()
	buf := newBuffer(uintptr(hdcW), rc)
	hdc := buf.hdc
	fillRect(hdc, &rc, colors.bar)
	edge := win.RECT{Right: rc.Right, Bottom: 1}
	fillRect(hdc, &edge, colors.barLine)

	line := colors.textDisabled
	swatch(hdc, cb.parts[partColor2], a.color2(), line)
	swatch(hdc, cb.parts[partColor1], a.color1(), line)
	for i, s := range swatches {
		border := line
		if cb.hot == i || cb.held == i {
			border = colors.text
		}
		swatch(hdc, cb.parts[i], s.c, border)
	}
	more := cb.parts[partMore]
	switch partMore {
	case cb.held:
		roundRect(hdc, more, a.px(6), colors.pressed, noColor)
	case cb.hot:
		roundRect(hdc, more, a.px(6), colors.hot, noColor)
	}
	icon := a.px(20)
	drawIcon(hdc, "color", (more.Left+more.Right-icon)/2, (more.Top+more.Bottom-icon)/2, int(icon), colors.text)

	// At the right, from the right: how large the picture shows, how large
	// it is, how large what is selected is and where the mouse is.
	old, _, _ := procSelectObject.Call(hdc, a.font)
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	procSetTextColor.Call(hdc, uintptr(colors.text))
	size := a.pic.Bounds().Size()
	where, chosen := a.view.status()
	x := rc.Right - a.px(12)
	for i, text := range []string{
		fmt.Sprintf("%d%%", zooms[a.view.zoom]),
		fmt.Sprintf("%d × %d px", size.X, size.Y),
		chosen,
		where,
	} {
		// The first two are always there. The others have their own room,
		// so what is left of them does not jump.
		w := textWidth(hdc, text)
		switch i {
		case 0:
			w = max(w, textWidth(hdc, "800%"))
		case 2, 3:
			w = max(w, textWidth(hdc, "0000 × 0000 px"))
		}
		if x-w < cb.width {
			break
		}
		part := win.RECT{Left: x - w, Top: 1, Right: x, Bottom: rc.Bottom}
		drawText(hdc, text, &part, dtSingleLine|dtVCenter|dtNoPrefix)
		x -= w + a.px(12)
		if i < 3 {
			sep := win.RECT{Left: x, Top: a.px(14), Right: x + 1, Bottom: rc.Bottom - a.px(13)}
			fillRect(hdc, &sep, colors.barLine)
			x -= a.px(12)
		}
	}
	procSelectObject.Call(hdc, old)
	buf.show(uintptr(hdcW))
}
