//go:build windows

package ui

// The toolbar: a button for every tool, the width of the line and whether
// a shape gets an inside. It is painted here, flat, with the Fluent icons,
// in the light or the dark colours, as in the other 4win apps.

import (
	"fmt"
	"image/color"
	"syscall"
	"time"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

type tbItem struct {
	id    uint16
	icon  string
	tip   string
	text  bool // the button has a text next to its icon, see label
	drop  bool // the button opens a menu
	split bool // the arrow in the button opens a menu
	sep   bool // a line between two groups of buttons

	rc, arrow win.RECT // where it is
}

// Toolbar is the window with the buttons.
type Toolbar struct {
	app     *App
	ctl     *ui.Control
	items   []*tbItem
	width   int32   // of all buttons together
	hot     *tbItem // under the mouse
	pressed *tbItem // held down
	open    *tbItem // whose menu is open

	// The button whose menu just closed, and when. A click on a button
	// closes its menu, and should not open it again.
	closed   *tbItem
	closedAt time.Time

	tooltip win.HWND
	tips    [][]uint16
}

func newToolbar(parent ui.Parent, app *App) *Toolbar {
	tb := &Toolbar{app: app}
	tb.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("paint4win.toolbar").
		ClassBrush(win.HBRUSH(0)).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_CLIPSIBLINGS).
		ExStyle(co.WS_EX_LEFT).
		Size(400, 40))
	for t := toolSelect; t < toolCount; t++ {
		if t == toolLine {
			tb.items = append(tb.items, &tbItem{sep: true})
		}
		tb.items = append(tb.items, &tbItem{id: cmdToolFirst + uint16(t), icon: tools[t].icon,
			tip:   toolName(t) + " (" + tools[t].key + "): " + tools[t].tip,
			split: t == toolHighlight || t == toolHide})
	}
	tb.items = append(tb.items,
		&tbItem{sep: true},
		&tbItem{id: cmdSize, icon: "line_thickness", tip: "Size ([ and ]): the width of a line", text: true, drop: true},
		&tbItem{id: cmdFilled, icon: "color_fill", tip: "Filled shapes: a shape gets an inside of color 2"})
	tb.events()
	return tb
}

func (tb *Toolbar) Hwnd() win.HWND { return tb.ctl.Hwnd() }

// topLine is the height of the line between the menu bar and the toolbar
// in dark mode, at the top of the toolbar. In light mode Windows draws the
// lines under the menu bar.
func (tb *Toolbar) topLine() int32 {
	if ownBar {
		return 1
	}
	return 0
}

// Height is the height of the toolbar.
func (tb *Toolbar) Height() int32 { return tb.topLine() + tb.app.px(40) }

// Width is the width that all buttons need.
func (tb *Toolbar) Width() int32 { return tb.width }

// label is the text next to the icon of a button.
func (tb *Toolbar) label(it *tbItem) string {
	if it.text {
		return fmt.Sprintf("%d px", tb.app.width())
	}
	return ""
}

// Layout places the buttons. They change with the font and the scale of
// the screen.
func (tb *Toolbar) Layout() {
	h := tb.Hwnd()
	if h == 0 {
		return
	}
	a := tb.app
	hdc, err := h.GetDC()
	if err != nil {
		return
	}
	old, _, _ := procSelectObject.Call(uintptr(hdc), a.font)
	top, bottom := tb.topLine()+a.px(4), tb.Height()-a.px(4)-1
	x := a.px(6)
	for _, it := range tb.items {
		it.rc, it.arrow = win.RECT{}, win.RECT{}
		if it.sep {
			it.rc = win.RECT{Left: x, Top: top + a.px(3), Right: x + a.px(9), Bottom: bottom - a.px(3)}
			x += a.px(9)
			continue
		}
		w := a.px(8) + a.px(20) + a.px(8)
		if it.text {
			// Room for the widest text, so the buttons after it stay where
			// they are.
			w += a.px(4) + max(textWidth(uintptr(hdc), tb.label(it)), textWidth(uintptr(hdc), "00 px"))
		}
		if it.drop || it.split {
			w += a.px(12)
		}
		it.rc = win.RECT{Left: x, Top: top, Right: x + w, Bottom: bottom}
		if it.split {
			it.arrow = win.RECT{Left: it.rc.Right - a.px(18), Top: top, Right: it.rc.Right, Bottom: bottom}
		}
		x += w + a.px(2)
	}
	tb.width = x + a.px(4)
	procSelectObject.Call(uintptr(hdc), old)
	h.ReleaseDC(hdc)
	tb.updateTooltips()
	invalidate(h)
}

func (tb *Toolbar) hit(pt win.POINT) *tbItem {
	for _, it := range tb.items {
		if !it.sep && inRect(it.rc, pt) {
			return it
		}
	}
	return nil
}

// Drop opens the menu of a button, as a click on it does.
func (tb *Toolbar) Drop(id uint16) {
	for _, it := range tb.items {
		if it.id == id && !it.sep && it.rc.Right > it.rc.Left && tb.app.allowed(id) {
			tb.drop(it)
			return
		}
	}
}

func (tb *Toolbar) drop(it *tbItem) {
	h := tb.Hwnd()
	tb.open = it
	invalidate(h)
	h.UpdateWindow()
	at := win.POINT{X: it.rc.Left, Y: it.rc.Bottom}
	h.ClientToScreenPt(&at)
	send(tb.tooltip, ttmActivate, 0, 0) // no tip over the menu
	chosen := tb.app.dropMenu(it.id, at)
	send(tb.tooltip, ttmActivate, 1, 0)
	tb.open, tb.closed, tb.closedAt = nil, it, time.Now()
	invalidate(h)
	if chosen != 0 {
		tb.app.command(chosen)
	}
}

func (tb *Toolbar) events() {
	on := tb.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		tb.createTooltip()
		return 0
	})
	on.WmSize(func(_ ui.WmSize) { invalidate(tb.Hwnd()) })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(tb.paint)
	on.WmMouseMove(func(p ui.WmMouse) {
		if it := tb.hit(mousePos(p.Raw.LParam)); it != tb.hot {
			tb.hot = it
			invalidate(tb.Hwnd())
		}
		trackLeave(tb.Hwnd())
	})
	on.Wm(co.WM_MOUSELEAVE, func(_ ui.Wm) uintptr {
		if tb.hot != nil {
			tb.hot = nil
			invalidate(tb.Hwnd())
		}
		return 0
	})
	down := func(p ui.WmMouse) {
		pt := mousePos(p.Raw.LParam)
		it := tb.hit(pt)
		if it == nil || !tb.app.allowed(it.id) {
			return
		}
		if it.drop || it.split && inRect(it.arrow, pt) {
			if it != tb.closed || time.Since(tb.closedAt) > 200*time.Millisecond {
				tb.drop(it)
			}
			return
		}
		tb.pressed = it
		procSetCapture.Call(uintptr(tb.Hwnd()))
		invalidate(tb.Hwnd())
	}
	on.WmLButtonDown(down)
	on.WmLButtonDblClk(down) // the second of two fast clicks
	on.WmLButtonUp(func(p ui.WmMouse) {
		it := tb.pressed
		if it == nil {
			return
		}
		tb.pressed = nil
		procReleaseCapture.Call()
		invalidate(tb.Hwnd())
		if tb.hit(mousePos(p.Raw.LParam)) == it {
			tb.app.command(it.id)
		}
	})
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) {
		if tb.pressed != nil {
			tb.pressed = nil
			invalidate(tb.Hwnd())
		}
	})
}

func (tb *Toolbar) paint() {
	h := tb.Hwnd()
	var ps win.PAINTSTRUCT
	hdcW, err := h.BeginPaint(&ps)
	if err != nil {
		return
	}
	defer h.EndPaint(&ps)
	rc, _ := h.GetClientRect()
	buf := newBuffer(uintptr(hdcW), rc)
	hdc := buf.hdc
	fillRect(hdc, &rc, colors.bar)
	if top := tb.topLine(); top > 0 {
		edge := win.RECT{Right: rc.Right, Bottom: top}
		fillRect(hdc, &edge, colors.barLine)
	}
	edge := win.RECT{Top: rc.Bottom - 1, Right: rc.Right, Bottom: rc.Bottom}
	fillRect(hdc, &edge, colors.barLine)
	old, _, _ := procSelectObject.Call(hdc, tb.app.font)
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	for _, it := range tb.items {
		if it.rc.Right > it.rc.Left {
			tb.paintItem(hdc, it)
		}
	}
	procSelectObject.Call(hdc, old)
	buf.show(uintptr(hdcW))
}

func (tb *Toolbar) paintItem(hdc uintptr, it *tbItem) {
	a := tb.app
	r := it.rc
	if it.sep {
		x := (r.Left + r.Right) / 2
		edge := win.RECT{Left: x, Top: r.Top, Right: x + 1, Bottom: r.Bottom}
		fillRect(hdc, &edge, colors.barLine)
		return
	}
	fg := colors.text
	switch {
	case !a.allowed(it.id):
		fg = colors.textDisabled
	case tb.pressed == it || tb.open == it:
		roundRect(hdc, r, a.px(6), colors.pressed, noColor)
	case a.checked(it.id):
		roundRect(hdc, r, a.px(6), colors.checked, colors.checkedLine)
	case tb.hot == it:
		roundRect(hdc, r, a.px(6), colors.hot, noColor)
	}
	size := a.px(20)
	x, y := r.Left+a.px(8), (r.Top+r.Bottom-size)/2
	if it.id == cmdToolFirst+uint16(toolHighlight) {
		// The colour of the highlight, in a bar under it.
		y -= a.px(2)
		bar := win.RECT{Left: x + a.px(1), Top: y + size, Right: x + size - a.px(1), Bottom: y + size + a.px(3)}
		c := a.highlightColor()
		fillRect(hdc, &bar, colorRef(c.R, c.G, c.B))
		if near(c, colors.bar) {
			around := win.RECT{Left: bar.Left - 1, Top: bar.Top - 1, Right: bar.Right + 1, Bottom: bar.Bottom + 1}
			frame(hdc, around, 1, colors.textDisabled)
		}
	}
	drawIcon(hdc, it.icon, x, y, int(size), fg)
	x += size
	if label := tb.label(it); label != "" {
		procSetTextColor.Call(hdc, uintptr(fg))
		text := win.RECT{Left: x + a.px(4), Top: r.Top, Right: r.Right, Bottom: r.Bottom}
		drawText(hdc, label, &text, dtSingleLine|dtVCenter|dtNoPrefix)
	}
	if it.drop || it.split {
		chevron := a.px(10)
		drawIcon(hdc, "chevron_down", r.Right-a.px(6)-chevron, (r.Top+r.Bottom-chevron)/2+a.px(1), int(chevron), fg)
	}
}

// near tells that a colour is hard to tell from a colour of Windows, which
// has blue first.
func near(c color.RGBA, to uint32) bool {
	apart := func(a uint8, b uint32) int { return max(int(a), int(b&0xFF)) - min(int(a), int(b&0xFF)) }
	return apart(c.R, to)+apart(c.G, to>>8)+apart(c.B, to>>16) < 160
}

// ---- tooltips ----

// newTooltip makes the window that shows the tips of a window.
func newTooltip(owner win.HWND) win.HWND {
	hInst, _ := owner.HInstance()
	h, _, _ := procCreateWindowExW.Call(0x00000008, // WS_EX_TOPMOST
		uintptr(unsafe.Pointer(utf16Ptr("tooltips_class32"))), 0,
		uintptr(co.WS_POPUP)|0x01|0x02, // TTS_ALWAYSTIP | TTS_NOPREFIX
		0x80000000, 0x80000000, 0x80000000, 0x80000000, uintptr(owner), 0, uintptr(hInst), 0)
	return win.HWND(h)
}

func (tb *Toolbar) createTooltip() { tb.tooltip = newTooltip(tb.Hwnd()) }

// toolInfo is TOOLINFOW.
type toolInfo struct {
	size     uint32
	flags    uint32
	hwnd     uintptr
	id       uintptr
	rect     win.RECT
	hinst    uintptr
	text     *uint16
	lparam   uintptr
	reserved uintptr
}

const (
	ttmActivate = co.WM(wmUser + 1)
	ttmAddTool  = co.WM(wmUser + 50)
	ttmDelTool  = co.WM(wmUser + 51)
	ttfSubclass = 0x0010
)

// tip is a text that is shown when the mouse rests in a rectangle.
type tip struct {
	text string
	rect win.RECT
}

// setTips puts tips on a window, in the place of those that it had. The
// texts are kept in old, which the tooltip reads from.
func setTips(tooltip, owner win.HWND, old [][]uint16, tips []tip) [][]uint16 {
	if tooltip == 0 {
		return old
	}
	for i := range old {
		ti := toolInfo{hwnd: uintptr(owner), id: uintptr(i + 1)}
		ti.size = uint32(unsafe.Sizeof(ti))
		send(tooltip, ttmDelTool, 0, uintptr(unsafe.Pointer(&ti)))
	}
	old = old[:0]
	for _, t := range tips {
		text, _ := syscall.UTF16FromString(t.text)
		old = append(old, text)
		ti := toolInfo{flags: ttfSubclass, hwnd: uintptr(owner), id: uintptr(len(old)), rect: t.rect, text: &text[0]}
		ti.size = uint32(unsafe.Sizeof(ti))
		send(tooltip, ttmAddTool, 0, uintptr(unsafe.Pointer(&ti)))
	}
	return old
}

// updateTooltips puts a tip on every button.
func (tb *Toolbar) updateTooltips() {
	var tips []tip
	for _, it := range tb.items {
		if it.tip != "" && it.rc.Right > it.rc.Left {
			tips = append(tips, tip{it.tip, it.rc})
		}
	}
	tb.tips = setTips(tb.tooltip, tb.Hwnd(), tb.tips, tips)
}
