//go:build windows

package ui

// The part of the window between the toolbar and the bar with the
// colours: the picture, with scroll bars when it does not fit. The mouse
// paints on it, makes objects on it, and moves and changes those.

import (
	"fmt"
	"image"

	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	wmMouseWheel  = co.WM(0x020A)
	wmMouseHWheel = co.WM(0x020E)

	// markLine is the colour of the lines and the handles around what is
	// selected. It is #0078D7.
	markLine = 0x00D77800
)

// zooms lists how large the picture can be shown, in hundredths. At each
// of them a whole number of pixels of the picture is a whole number of
// pixels of the screen.
var zooms = []int{25, 50, 100, 200, 300, 400, 600, 800}

// zoomActual is the place in zooms of the picture at its real size.
const zoomActual = 2

// dragKind is what the mouse does while a button is held down.
type dragKind int

const (
	dragNone   dragKind = iota
	dragStroke          // a line of the pencil, the brush or the eraser
	dragCreate          // an object is made
	dragMove            // an object is moved
	dragHandle          // a handle of an object is pulled
	dragMark            // a part of the picture is marked
	dragHide            // the box is drawn that is to be hidden
	dragCanvas          // a handle of the picture is pulled, for another size
)

// Canvas is the window with the picture.
type Canvas struct {
	app *App
	ctl *ui.Control

	pic    *picture // the picture as it shows
	zoom   int      // which of zooms
	sx, sy int32    // how far it is scrolled
	sizing bool     // the scroll bars are being set

	sel     *paint.Object   // the object that is selected
	marquee image.Rectangle // the part of the picture that is marked
	adorned win.RECT        // where the lines and the handles of those are

	drag     dragKind
	stroke   *paint.Stroke // the line that is being drawn
	from, to image.Point   // where the mouse went down and where it is, on the picture
	down     win.POINT     // where it went down, in the window
	moved    bool          // it went far enough to mean it
	handle   int           // the handle that is pulled
	was      *paint.Object // the object as it was when the mouse went down
	second   bool          // the right button draws, with the colours the other way around
	copying  bool          // a copy of the object is moved

	text typing // the text that is being typed

	at     image.Point // where the mouse is on the picture
	inside bool        // and whether it is on it

	// The right button gave up what the left one was doing, or drew, and
	// opens no menu when it comes up.
	noMenu bool
}

func newCanvas(parent ui.Parent, app *App) *Canvas {
	c := &Canvas{app: app, zoom: zoomActual}
	c.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("paint4win.canvas").
		ClassBrush(win.HBRUSH(0)).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_CLIPSIBLINGS|co.WS_CLIPCHILDREN|co.WS_HSCROLL|co.WS_VSCROLL).
		ExStyle(co.WS_EX_LEFT).
		Position(0, 40).Size(400, 60))
	c.events()
	return c
}

func (c *Canvas) Hwnd() win.HWND { return c.ctl.Hwnd() }

// ---- places ----

// scale is how large the picture shows, in hundredths.
func (c *Canvas) scale() int32 { return int32(zooms[c.zoom]) }

// margin is the room around the picture, in which its handles are.
func (c *Canvas) margin() int32 { return c.app.px(10) }

// Size is the room that the picture asks for, with what is around it.
func (c *Canvas) Size() (int32, int32) {
	size := c.app.pic.Bounds().Size()
	return int32(size.X)*c.scale()/100 + 2*c.margin(), int32(size.Y)*c.scale()/100 + 2*c.margin()
}

// origin is where the left top of the picture is in the window.
func (c *Canvas) origin() win.POINT {
	return win.POINT{X: c.margin() - c.sx, Y: c.margin() - c.sy}
}

// toWin is the place in the window of the left top of a pixel of the
// picture.
func (c *Canvas) toWin(p image.Point) win.POINT {
	o := c.origin()
	return win.POINT{X: o.X + int32(p.X)*c.scale()/100, Y: o.Y + int32(p.Y)*c.scale()/100}
}

// middle is the place in the window of the middle of a pixel.
func (c *Canvas) middle(p image.Point) win.POINT {
	pt := c.toWin(p)
	return win.POINT{X: pt.X + c.scale()/200, Y: pt.Y + c.scale()/200}
}

// winRect is where a rectangle of the picture is in the window.
func (c *Canvas) winRect(r image.Rectangle) win.RECT {
	a, b := c.toWin(r.Min), c.toWin(r.Max)
	return win.RECT{Left: a.X, Top: a.Y, Right: b.X, Bottom: b.Y}
}

// picRect is where the picture is in the window.
func (c *Canvas) picRect() win.RECT { return c.winRect(c.app.pic.Bounds()) }

// floorDiv divides, and rounds down below zero as well.
func floorDiv(a, b int32) int32 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// toPic is the pixel of the picture at a place in the window. It can be
// one that the picture has not.
func (c *Canvas) toPic(pt win.POINT) image.Point {
	o := c.origin()
	return image.Pt(int(floorDiv((pt.X-o.X)*100, c.scale())), int(floorDiv((pt.Y-o.Y)*100, c.scale())))
}

// clamp is the place on the picture, or on its edge, that is nearest to a
// place.
func (c *Canvas) clamp(p image.Point) image.Point {
	size := c.app.pic.Bounds().Size()
	return image.Pt(max(0, min(p.X, size.X)), max(0, min(p.Y, size.Y)))
}

// reach is how far from an object the mouse can be to mean it, in pixels
// of the picture.
func (c *Canvas) reach() int { return int(c.app.px(3)) * 100 / int(c.scale()) }

// corner is the pixel of the picture at the left top of what the window
// shows of it.
func (c *Canvas) corner() image.Point {
	p := c.toPic(win.POINT{X: c.margin(), Y: c.margin()})
	return image.Pt(max(p.X, 0), max(p.Y, 0))
}

func inflate(rc win.RECT, by int32) win.RECT {
	return win.RECT{Left: rc.Left - by, Top: rc.Top - by, Right: rc.Right + by, Bottom: rc.Bottom + by}
}

// ---- what shows ----

// Show shows another picture, at its real size.
func (c *Canvas) Show() {
	c.zoom, c.sx, c.sy = zoomActual, 0, 0
	c.rebuild()
}

// rebuild makes the picture as it shows anew.
func (c *Canvas) rebuild() {
	if c.Hwnd() == 0 {
		return
	}
	p := c.app.pic
	img := p.Image()
	p.Changed()
	c.pic.free()
	c.pic = pictureOf(img)
	c.updateScroll()
	invalidate(c.Hwnd())
}

// refresh shows the picture after it changed.
func (c *Canvas) refresh() {
	p := c.app.pic
	if c.sel != nil && p.Index(c.sel) < 0 {
		c.sel = nil // Undo took it off
	}
	c.marquee = c.marquee.Intersect(p.Bounds())
	img := p.Image()
	if c.pic == nil || c.pic.w != img.Rect.Dx() || c.pic.h != img.Rect.Dy() {
		c.rebuild()
	} else if r := p.Changed(); !r.Empty() {
		c.pic.set(img, r)
		invalidateRect(c.Hwnd(), inflate(c.winRect(r), 1))
	}
	c.adorn()
	c.app.foot.status()
}

// showStroke shows a part of the line that is being drawn.
func (c *Canvas) showStroke(r image.Rectangle) {
	if c.pic == nil || c.stroke == nil || r.Empty() {
		return
	}
	c.pic.set(c.stroke.Image(), r)
	invalidateRect(c.Hwnd(), inflate(c.winRect(r), 1))
}

// adorn paints the lines and the handles around what is selected anew,
// where they were and where they are.
func (c *Canvas) adorn() {
	invalidateRect(c.Hwnd(), c.adorned)
	var r image.Rectangle
	if c.sel != nil {
		r = c.sel.Bounds()
	}
	r = r.Union(c.marquee)
	if c.drag == dragMark || c.drag == dragHide {
		r = r.Union(c.band())
	}
	c.adorned = win.RECT{}
	if !r.Empty() {
		c.adorned = inflate(c.winRect(r), c.app.px(8))
		invalidateRect(c.Hwnd(), c.adorned)
	}
}

// band is the box that the mouse is drawing, on the picture.
func (c *Canvas) band() image.Rectangle {
	return image.Rectangle{Min: c.from, Max: c.to}.Canon()
}

// ---- what is selected ----

// selected is the object that is selected, nil for none.
func (c *Canvas) selected() *paint.Object {
	if c.sel != nil && c.app.pic.Index(c.sel) < 0 {
		c.sel = nil
	}
	return c.sel
}

// index is the number of the object that is selected, -1 for none.
func (c *Canvas) index() int {
	if c.sel == nil {
		return -1
	}
	return c.app.pic.Index(c.sel)
}

// choose selects the object with a number.
func (c *Canvas) choose(i int) {
	c.sel, c.marquee = c.app.pic.Object(i), image.Rectangle{}
	c.adorn()
	c.app.update()
}

// deselect selects no object.
func (c *Canvas) deselect() {
	if c.sel != nil {
		c.sel = nil
		c.adorn()
		c.app.update()
	}
}

// marked tells that a part of the picture is marked.
func (c *Canvas) marked() bool { return !c.marquee.Empty() }

// mark marks a part of the picture.
func (c *Canvas) mark(r image.Rectangle) {
	c.sel, c.marquee = nil, r.Intersect(c.app.pic.Bounds())
	c.adorn()
	c.app.update()
}

func (c *Canvas) unmark() {
	if c.marked() {
		c.marquee = image.Rectangle{}
		c.adorn()
		c.app.update()
	}
}

// put gives the object that is selected another shape, place or text.
func (c *Canvas) put(o *paint.Object) {
	i := c.index()
	if i < 0 {
		return
	}
	c.app.pic.Set(i, o)
	c.sel = c.app.pic.Object(i)
	c.refresh()
}

// set changes the object that is selected, as a command asks.
func (c *Canvas) set(o *paint.Object) {
	c.put(o)
	c.placeEdit()
}

// delete takes off the picture what is selected: an object, or what is in
// the part that is marked.
func (c *Canvas) delete() {
	a := c.app
	switch {
	case c.selected() != nil:
		i := c.index()
		c.sel = nil
		a.pic.Delete(i)
		a.changed()
	case c.marked():
		if a.pic.Erase(c.marquee, a.color2()) {
			a.changed()
		}
	}
}

// crop makes the part that is marked, or the box of the object that is
// selected, the picture.
func (c *Canvas) crop() {
	a := c.app
	c.settle()
	r := c.marquee
	if o := c.selected(); !c.marked() && o != nil {
		r = o.Box
	}
	c.marquee = image.Rectangle{}
	if a.pic.Crop(r) {
		a.changed()
	} else {
		c.adorn()
	}
}

// settle ends what the mouse and the keys are busy with, so a command
// finds the picture as it shows.
func (c *Canvas) settle() {
	c.cancelDrag()
	c.endTyping()
}

// cancel gives up what is being done, with Esc: what the mouse draws, the
// text that is typed, which stays, and then what is selected.
func (c *Canvas) cancel() {
	switch {
	case c.drag != dragNone:
		c.cancelDrag()
	case c.typing():
		c.endTyping()
	case c.sel != nil:
		c.deselect()
	default:
		c.unmark()
	}
}

// drop forgets all that has to do with the picture, which is about to be
// another one.
func (c *Canvas) drop() {
	if c.drag != dragNone {
		c.drag, c.stroke = dragNone, nil
		procReleaseCapture.Call()
	}
	c.closeEdit()
	c.sel, c.was, c.marquee = nil, nil, image.Rectangle{}
}

// ---- scrolling and zooming ----

// room returns how much of the window shows the picture, from the size of
// the window with its scroll bars. A bar that is needed takes room from
// the other direction, which can make the other bar needed too.
func (c *Canvas) room() (int32, int32) {
	wr, _ := c.Hwnd().GetWindowRect()
	w, h := wr.Right-wr.Left, wr.Bottom-wr.Top
	cw, ch := c.Size()
	barW, barH := metric(2, c.app.dpi), metric(3, c.app.dpi) // SM_CXVSCROLL, SM_CYHSCROLL
	across, down := cw > w, ch > h
	if across && !down {
		down = ch > h-barH
	} else if down && !across {
		across = cw > w-barW
	}
	if down {
		w -= barW
	}
	if across {
		h -= barH
	}
	return max(w, 1), max(h, 1)
}

// updateScroll sets the scroll bars to the size of the picture and of the
// window. A bar is there when the picture does not fit.
func (c *Canvas) updateScroll() {
	h := c.Hwnd()
	if h == 0 || c.sizing {
		return
	}
	c.sizing = true // a bar that comes or goes changes the size of the window
	defer func() { c.sizing = false }()
	cw, ch := c.Size()
	w, hgt := c.room()
	c.sx = c.setBar(co.SBB_HORZ, cw, w, c.sx)
	c.sy = c.setBar(co.SBB_VERT, ch, hgt, c.sy)
	c.placeEdit()
}

// setBar sets a scroll bar for a length of which a page shows, and returns
// the place that it scrolled to.
func (c *Canvas) setBar(bar co.SBB, length, page, pos int32) int32 {
	pos = max(0, min(pos, length-page))
	var si win.SCROLLINFO
	si.SetCbSize()
	si.Mask = co.SIF_RANGE | co.SIF_PAGE | co.SIF_POS
	si.Max, si.Page, si.Pos = max(length-1, 0), uint32(max(page, 1)), pos
	c.Hwnd().SetScrollInfo(bar, &si, true)
	return pos
}

// scrollTo scrolls a bar to a place.
func (c *Canvas) scrollTo(bar co.SBB, pos int32) {
	cw, ch := c.Size()
	w, h := c.room()
	before := win.POINT{X: c.sx, Y: c.sy}
	if bar == co.SBB_HORZ {
		c.sx = c.setBar(bar, cw, w, pos)
	} else {
		c.sy = c.setBar(bar, ch, h, pos)
	}
	if before.X != c.sx || before.Y != c.sy {
		c.adorned = win.RECT{}
		c.adorn()
		c.placeEdit()
		invalidate(c.Hwnd())
	}
}

func (c *Canvas) scroll(bar co.SBB, p ui.Wm) {
	var si win.SCROLLINFO
	si.SetCbSize()
	si.Mask = co.SIF_ALL
	if c.Hwnd().GetScrollInfo(bar, &si) != nil {
		return
	}
	pos, step := si.Pos, c.app.px(40)
	switch co.SB_REQ(uint16(p.WParam)) {
	case 0: // SB_LINEUP
		pos -= step
	case 1: // SB_LINEDOWN
		pos += step
	case 2: // SB_PAGEUP
		pos -= int32(si.Page)
	case 3: // SB_PAGEDOWN
		pos += int32(si.Page)
	case 4, 5: // SB_THUMBPOSITION, SB_THUMBTRACK
		pos = si.TrackPos
	case 6: // SB_TOP
		pos = 0
	case 7: // SB_BOTTOM
		pos = si.Max
	default:
		return
	}
	c.scrollTo(bar, pos)
}

// zoomBy shows the picture a step larger or smaller. The place of the
// window at stays on the same pixel of the picture; without it the middle
// of the window does.
func (c *Canvas) zoomBy(steps int, at *win.POINT) { c.setZoom(c.zoom+steps, at) }

func (c *Canvas) setZoom(zoom int, at *win.POINT) {
	zoom = max(0, min(zoom, len(zooms)-1))
	if zoom == c.zoom || c.Hwnd() == 0 {
		return
	}
	c.settle()
	pt := win.POINT{}
	if at != nil {
		pt = *at
	} else {
		w, h := c.room()
		pt = win.POINT{X: w / 2, Y: h / 2}
	}
	// The place on the picture that stays where it is, in pixels of it.
	o := c.origin()
	x, y := float64(pt.X-o.X)*100/float64(c.scale()), float64(pt.Y-o.Y)*100/float64(c.scale())
	c.zoom = zoom
	c.sx = int32(x*float64(c.scale())/100) + c.margin() - pt.X
	c.sy = int32(y*float64(c.scale())/100) + c.margin() - pt.Y
	c.updateScroll()
	c.adorned = win.RECT{}
	c.adorn()
	invalidate(c.Hwnd())
	c.app.update()
}

// ---- events ----

func (c *Canvas) events() {
	on := c.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		c.createEdit()
		return 0
	})
	on.WmSize(func(_ ui.WmSize) { c.updateScroll() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(c.paint)
	on.WmDestroy(func() {
		c.pic.free()
		c.pic = nil
		c.text.free()
	})
	on.Wm(co.WM_HSCROLL, func(p ui.Wm) uintptr {
		c.scroll(co.SBB_HORZ, p)
		return 0
	})
	on.Wm(co.WM_VSCROLL, func(p ui.Wm) uintptr {
		c.scroll(co.SBB_VERT, p)
		return 0
	})
	wheel := func(bar co.SBB, sign int32) func(p ui.Wm) uintptr {
		return func(p ui.Wm) uintptr {
			turn := sign * int32(int16(uint16(p.WParam>>16)))
			switch {
			case bar == co.SBB_VERT && keyDown(vkControl):
				// Larger or smaller, around where the mouse is.
				pt := mousePos(p.LParam) // on the screen
				c.Hwnd().ScreenToClientPt(&pt)
				if turn > 0 {
					c.zoomBy(1, &pt)
				} else if turn < 0 {
					c.zoomBy(-1, &pt)
				}
			case bar == co.SBB_VERT && !keyDown(vkShift):
				c.scrollTo(bar, c.sy-turn*c.app.px(48)/120)
			default:
				c.scrollTo(co.SBB_HORZ, c.sx-turn*c.app.px(48)/120)
			}
			return 0
		}
	}
	on.Wm(wmMouseWheel, wheel(co.SBB_VERT, 1))
	on.Wm(wmMouseHWheel, wheel(co.SBB_HORZ, -1))

	on.WmLButtonDown(func(p ui.WmMouse) { c.press(mousePos(p.Raw.LParam), false, false) })
	on.WmLButtonDblClk(func(p ui.WmMouse) { c.press(mousePos(p.Raw.LParam), false, true) })
	on.WmRButtonDown(func(p ui.WmMouse) { c.press(mousePos(p.Raw.LParam), true, false) })
	on.WmRButtonDblClk(func(p ui.WmMouse) { c.press(mousePos(p.Raw.LParam), true, false) })
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(c.Hwnd())
		c.moveTo(mousePos(p.Raw.LParam))
	})
	on.Wm(co.WM_MOUSELEAVE, func(_ ui.Wm) uintptr {
		if c.inside {
			c.inside = false
			c.app.foot.status()
		}
		return 0
	})
	on.WmLButtonUp(func(p ui.WmMouse) {
		if !c.second {
			c.release(mousePos(p.Raw.LParam))
		}
	})
	on.WmRButtonUp(func(p ui.WmMouse) {
		if c.second {
			c.release(mousePos(p.Raw.LParam))
		}
		// Windows makes the message for the menu of this one.
		c.Hwnd().DefWindowProc(co.WM_RBUTTONUP, p.Raw.WParam, p.Raw.LParam)
	})
	on.Wm(co.WM_CONTEXTMENU, func(p ui.Wm) uintptr {
		quiet := c.noMenu
		c.noMenu = false
		if quiet || c.drag != dragNone || c.typing() {
			return 0
		}
		at := mousePos(p.LParam)   // on the screen
		if int32(p.LParam) == -1 { // the key for the menu
			at = c.toWin(c.corner())
			c.Hwnd().ClientToScreenPt(&at)
		}
		c.app.contextMenu(at)
		return 0
	})
	// Another window took the mouse: what was being drawn is given up.
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) { c.cancelDrag() })
	on.WmKeyDown(func(p ui.WmKey) { c.key(p.VirtualKeyCode()) })
	on.WmChar(func(p ui.WmChar) { c.char(p.CharCode()) })
	on.Wm(co.WM_SETCURSOR, func(p ui.Wm) uintptr {
		h := c.Hwnd()
		if win.HWND(p.WParam) == h && uint16(p.LParam) == htClient {
			if pt, err := win.GetCursorPos(); err == nil && h.ScreenToClientPt(&pt) == nil {
				procSetCursor.Call(loadCursor(c.cursor(pt)))
				return 1
			}
		}
		return h.DefWindowProc(p.Msg, p.WParam, p.LParam)
	})
	c.editEvents()
}

// focus gives the keys to the picture, or to the text that is typed.
func (c *Canvas) focus() {
	if c.typing() {
		c.text.edit.SetFocus()
	} else {
		c.Hwnd().SetFocus()
	}
}

// The keys of the tools, of which a text can be typed when it is typed.
var toolKeys = map[rune]tool{
	's': toolSelect, 'p': toolPencil, 'b': toolBrush, 'e': toolEraser, 'f': toolFill, 'i': toolPicker,
	'l': toolLine, 'a': toolArrow, 'r': toolRect, 'o': toolEllipse, 't': toolText, 'c': toolCallout,
	'n': toolStep, 'h': toolHighlight, 'd': toolHide,
}

// char is a key that makes a letter: the tools have one each.
func (c *Canvas) char(r rune) {
	a := c.app
	if c.drag != dragNone || keyDown(vkControl) {
		return
	}
	if r >= 'A' && r <= 'Z' {
		r += 'a' - 'A'
	}
	switch r {
	case 'x':
		a.command(cmdSwapColors)
	case '[', ']':
		a.stepWidth(r == ']')
	default:
		if t, ok := toolKeys[r]; ok {
			a.command(cmdToolFirst + uint16(t))
		}
	}
}

// key is a key that makes no letter.
func (c *Canvas) key(vk co.VK) {
	a := c.app
	if c.drag != dragNone {
		return
	}
	by := image.Point{}
	switch vk {
	case co.VK_DELETE, co.VK_BACK:
		a.command(cmdDelete)
		return
	case co.VK_RETURN, co.VK_F2:
		a.command(cmdEditText)
		return
	case co.VK_LEFT:
		by.X = -1
	case co.VK_RIGHT:
		by.X = 1
	case co.VK_UP:
		by.Y = -1
	case co.VK_DOWN:
		by.Y = 1
	case co.VK_PRIOR, co.VK_NEXT:
		_, h := c.room()
		if vk == co.VK_PRIOR {
			h = -h
		}
		c.scrollTo(co.SBB_VERT, c.sy+h)
		return
	default:
		return
	}
	// The arrows move the object that is selected, by a pixel or by ten
	// with Shift. Without one they move the picture in the window.
	if o := c.selected(); o != nil {
		if keyDown(vkShift) {
			by = by.Mul(10)
		}
		c.put(o.Moved(by))
		a.changed()
		return
	}
	c.scrollTo(co.SBB_HORZ, c.sx+int32(by.X)*a.px(40))
	c.scrollTo(co.SBB_VERT, c.sy+int32(by.Y)*a.px(40))
}

// ---- the handles ----

// knobAt is where a handle of an object is in the window. The end of a
// line is in the middle of its pixel, and the corner of a box is at its
// edge.
func (c *Canvas) knobAt(o *paint.Object, p image.Point) win.POINT {
	if o.Kind == paint.Line || o.Kind == paint.Arrow || o.Kind == paint.Callout {
		return c.middle(p)
	}
	return c.toWin(p)
}

// near tells that a place in the window is on a handle that is at
// another.
func (c *Canvas) near(pt, knob win.POINT) bool {
	reach := c.app.px(5)
	return pt.X >= knob.X-reach && pt.X <= knob.X+reach && pt.Y >= knob.Y-reach && pt.Y <= knob.Y+reach
}

// handleAt is the handle of the object that is selected at a place in the
// window, -1 for none.
func (c *Canvas) handleAt(pt win.POINT) int {
	o := c.selected()
	if o == nil || c.typing() {
		return -1
	}
	for i, p := range o.Handles() {
		if c.near(pt, c.knobAt(o, p)) {
			return i
		}
	}
	return -1
}

// edges is where the handles of the picture are in the window: at the
// right, at the bottom and at the corner between those.
func (c *Canvas) edges() [3]win.POINT {
	rc, gap := c.picRect(), c.app.px(5)
	return [3]win.POINT{
		{X: rc.Right + gap, Y: (rc.Top + rc.Bottom) / 2},
		{X: (rc.Left + rc.Right) / 2, Y: rc.Bottom + gap},
		{X: rc.Right + gap, Y: rc.Bottom + gap},
	}
}

// edgeAt is the handle of the picture at a place in the window, -1 for
// none.
func (c *Canvas) edgeAt(pt win.POINT) int {
	if c.typing() {
		return -1
	}
	reach := c.app.px(4)
	for i, knob := range c.edges() {
		if pt.X >= knob.X-reach && pt.X <= knob.X+reach && pt.Y >= knob.Y-reach && pt.Y <= knob.Y+reach {
			return i
		}
	}
	return -1
}

// The pointers of the mouse for the handles of a box, clockwise from the
// left top.
var sideCursors = [8]uintptr{idcSizeNWSE, idcSizeNS, idcSizeNESW, idcSizeWE, idcSizeNWSE, idcSizeNS, idcSizeNESW, idcSizeWE}

// cursor is the pointer of the mouse at a place in the window.
func (c *Canvas) cursor(pt win.POINT) uintptr {
	a := c.app
	switch c.drag {
	case dragMove:
		return idcSizeAll
	case dragCanvas:
		return [3]uintptr{idcSizeWE, idcSizeNS, idcSizeNWSE}[c.handle]
	case dragNone:
	default:
		return idcCross
	}
	if e := c.edgeAt(pt); e >= 0 {
		return [3]uintptr{idcSizeWE, idcSizeNS, idcSizeNWSE}[e]
	}
	if _, makes := toolKinds[a.tool]; makes || a.tool == toolSelect {
		if h := c.handleAt(pt); h >= 0 {
			if side := c.sel.HandleSide(h); side >= 0 {
				return sideCursors[side]
			}
			return idcCross
		}
	}
	if !inRect(c.picRect(), pt) {
		return idcArrow
	}
	at := c.toPic(pt)
	under := a.pic.Object(a.pic.ObjectAt(at, c.reach()))
	switch a.tool {
	case toolSelect:
		if under != nil || c.marked() && at.In(c.marquee) {
			return idcSizeAll
		}
	case toolText:
		return idcIBeam
	case toolCallout:
		if under != nil && under.Lettered() {
			return idcIBeam
		}
	case toolStep:
		if under != nil && under.Kind == paint.Step {
			return idcSizeAll
		}
	}
	return idcCross
}

// ---- the mouse ----

// usesRight tells that a tool draws with the right button as well, in the
// other colour. Under the other tools that button opens the menu.
func usesRight(t tool) bool {
	switch t {
	case toolPencil, toolBrush, toolEraser, toolFill, toolPicker, toolLine, toolArrow, toolRect, toolEllipse:
		return true
	}
	return false
}

// begin starts what the mouse does until its button comes up.
func (c *Canvas) begin(kind dragKind) {
	c.drag = kind
	procSetCapture.Call(uintptr(c.Hwnd()))
}

// press is a button of the mouse that goes down: the right one with
// second, and for the second time in a short while with double.
func (c *Canvas) press(pt win.POINT, second, double bool) {
	a := c.app
	if c.drag != dragNone {
		// The other button gives up what this one is doing.
		c.noMenu = true
		c.cancelDrag()
		return
	}
	c.noMenu = false
	if c.typing() {
		// A click next to the text that is typed ends it, and no more.
		c.endTyping()
		if a.tool == toolText || a.tool == toolCallout {
			c.noMenu = true
			return
		}
	}
	c.Hwnd().SetFocus()
	at := c.toPic(pt)
	c.second, c.down, c.from, c.to, c.moved, c.copying, c.was = second, pt, at, at, false, false, nil
	on := inRect(c.picRect(), pt)
	t := a.tool
	_, makes := toolKinds[t]

	if !second {
		if e := c.edgeAt(pt); e >= 0 {
			size := a.pic.Bounds().Size()
			c.handle, c.to = e, image.Pt(size.X, size.Y)
			c.begin(dragCanvas)
			return
		}
		// A handle of the object that is selected, also under the tool
		// that made it: an arrow that is just drawn can be put right.
		if h := c.handleAt(pt); h >= 0 && (makes || t == toolSelect) {
			c.handle, c.was = h, c.sel
			a.pic.Begin()
			c.begin(dragHandle)
			return
		}
	}
	under := -1
	if on {
		under = a.pic.ObjectAt(at, c.reach())
	}
	if second && !usesRight(t) {
		// The menu is for what is under the mouse.
		switch {
		case under >= 0:
			c.choose(under)
		case !c.marked() || !at.In(c.marquee):
			c.deselect()
			c.unmark()
		}
		return
	}
	c.noMenu = second

	switch t {
	case toolSelect:
		switch {
		case c.marked() && at.In(c.marquee):
			// What is marked comes loose of the picture, to be moved.
			a.pic.Begin()
			i := a.pic.Lift(c.marquee, a.color2(), keyDown(vkControl))
			c.marquee = image.Rectangle{}
			c.choose(i)
			c.was = c.sel
			c.begin(dragMove)
			a.changed()
		case under >= 0:
			c.choose(under)
			if double {
				c.open()
				return
			}
			c.was, c.copying = c.sel, keyDown(vkControl)
			a.pic.Begin()
			c.begin(dragMove)
		default:
			c.deselect()
			c.unmark()
			c.from = c.clamp(at)
			c.to = c.from
			c.begin(dragMark)
		}
	case toolPencil, toolBrush, toolEraser:
		c.deselect()
		c.unmark()
		tip, ink, width := paint.Pencil, a.color1(), a.cfg.Width
		if second {
			ink = a.color2()
		}
		switch t {
		case toolBrush:
			tip = paint.Brush
		case toolEraser:
			ink, width = a.color2(), a.cfg.Eraser
		}
		c.stroke = a.pic.Stroke(tip, ink, width, at)
		c.begin(dragStroke)
		c.moved = true
		c.showStroke(c.stroke.Bounds())
	case toolFill:
		if on {
			ink := a.color1()
			if second {
				ink = a.color2()
			}
			restore := waitCursor()
			filled := a.pic.Fill(at, ink)
			restore()
			if filled {
				a.changed()
			}
		}
	case toolPicker:
		if col, ok := a.pic.ColorAt(at); ok && on {
			a.pick(col, second)
		}
	case toolLine, toolArrow, toolRect, toolEllipse, toolHighlight:
		// It shows when the mouse moves: a click makes nothing.
		c.unmark()
		a.pic.Begin()
		c.sel = a.pic.Object(a.pic.Add(a.style(paint.Between(toolKinds[t], at, at), second)))
		c.begin(dragCreate)
	case toolText, toolCallout:
		switch {
		case under >= 0 && a.pic.Object(under).Lettered():
			c.choose(under)
			c.startTyping()
		case t == toolText:
			if on {
				c.newText(at)
			}
		default:
			// From what it points at to where its text is.
			c.unmark()
			a.pic.Begin()
			o := a.style(&paint.Object{Kind: paint.Callout, To: at}, false)
			o.Typing = true
			o.Box = c.balloonAt(o, at)
			c.sel = a.pic.Object(a.pic.Add(o))
			c.begin(dragCreate)
		}
	case toolStep:
		switch {
		case under >= 0 && a.pic.Object(under).Kind == paint.Step:
			c.choose(under)
			if double {
				c.open()
				return
			}
			c.was = c.sel
			a.pic.Begin()
			c.begin(dragMove)
		case on:
			// The next number, which can be put in its place before the
			// button comes up.
			c.unmark()
			size := a.stepSize()
			min := at.Sub(image.Pt(size/2, size/2))
			a.pic.Begin()
			i := a.pic.Add(a.style(&paint.Object{Kind: paint.Step, Box: image.Rectangle{Min: min, Max: min.Add(image.Pt(size, size))}}, false))
			c.choose(i)
			c.was = c.sel
			c.begin(dragMove)
			c.refresh()
		}
	case toolHide:
		c.deselect()
		c.unmark()
		c.from = c.clamp(at)
		c.to = c.from
		c.begin(dragHide)
	}
}

// open is a double click on the object that is selected: its text is
// typed, or its number is asked.
func (c *Canvas) open() {
	switch o := c.selected(); {
	case o == nil:
	case o.Lettered():
		c.startTyping()
	case o.Kind == paint.Step:
		c.app.stepNumber()
	}
}

// balloonAt is the box of a callout whose text begins at a place: the
// place is at the middle of its left side.
func (c *Canvas) balloonAt(o *paint.Object, at image.Point) image.Rectangle {
	line := c.app.typer.Size(o.Font, " ").Y
	n := *o
	n.Box = image.Rectangle{}
	half := n.TextAt().Y + line/2
	min := at.Sub(image.Pt(0, half))
	return image.Rectangle{Min: min, Max: min}
}

// track remembers where the mouse is, for the bar at the bottom.
func (c *Canvas) track(at image.Point) {
	inside := at.In(c.app.pic.Bounds())
	if at != c.at || inside != c.inside {
		c.at, c.inside = at, inside
		c.app.foot.status()
	}
}

// moveTo takes what the mouse does on to where it is.
func (c *Canvas) moveTo(pt win.POINT) {
	a := c.app
	at := c.toPic(pt)
	c.track(at)
	if c.drag == dragNone {
		return
	}
	if !c.moved {
		// A hand that clicks moves a little.
		slop := a.px(3)
		if pt.X-c.down.X < slop && c.down.X-pt.X < slop && pt.Y-c.down.Y < slop && c.down.Y-pt.Y < slop {
			return
		}
		c.moved = true
		if c.drag == dragMove && c.copying && c.sel != nil {
			// The object stays where it is and a copy of it moves.
			n := *c.sel
			if n.Kind == paint.Step {
				n.Step = 0 // the next number
			}
			c.sel = a.pic.Object(a.pic.Add(&n))
			c.was = c.sel
		}
	}
	shift := keyDown(vkShift)
	switch c.drag {
	case dragStroke:
		// Shift keeps the line level.
		to := c.stroke.To
		if shift {
			to = c.stroke.Level
		}
		c.showStroke(to(at))
	case dragCreate:
		o := c.selected()
		if o == nil {
			return
		}
		c.to = at
		if o.Kind == paint.Callout {
			n := *o
			n.Box = c.balloonAt(o, at)
			c.put(&n)
			return
		}
		// Shift makes a square or a circle, and turns a line in steps.
		if shift && (o.Kind == paint.Line || o.Kind == paint.Arrow) {
			at = paint.Snap(c.from, at)
		} else if shift {
			at = paint.Square(c.from, at)
		}
		c.put(a.style(paint.Between(o.Kind, c.from, at), c.second))
	case dragMove:
		if c.was == nil {
			return
		}
		by := at.Sub(c.from)
		if shift { // level, or straight up or down
			if by.X*by.X > by.Y*by.Y {
				by.Y = 0
			} else {
				by.X = 0
			}
		}
		c.put(c.was.Moved(by))
	case dragHandle:
		if c.was != nil {
			c.put(c.was.Reshaped(c.handle, at, shift))
		}
	case dragMark, dragHide:
		to := c.clamp(at)
		if shift {
			to = c.clamp(paint.Square(c.from, to))
		}
		if to != c.to {
			c.to = to
			c.adorn()
			a.foot.status()
		}
	case dragCanvas:
		size := a.pic.Bounds().Size()
		w, h := size.X, size.Y
		if c.handle != 1 {
			w = max(1, min(at.X, 1<<15-1))
		}
		if c.handle != 0 {
			h = max(1, min(at.Y, 1<<15-1))
		}
		if w*h <= paint.MaxPixels && image.Pt(w, h) != c.to {
			c.to = image.Pt(w, h)
			invalidate(c.Hwnd())
			a.foot.status()
		}
	}
}

// release ends what the mouse does, as its button comes up: it is on the
// picture from now on.
func (c *Canvas) release(pt win.POINT) {
	a := c.app
	if c.drag == dragNone {
		return
	}
	c.moveTo(pt)
	kind, stroke := c.drag, c.stroke
	c.drag, c.stroke = dragNone, nil
	procReleaseCapture.Call()
	switch kind {
	case dragStroke:
		stroke.End()
		a.changed()
	case dragCreate:
		o := c.selected()
		switch {
		case o != nil && o.Kind == paint.Callout:
			if !c.moved {
				// A click: its text goes to the right of it and above it.
				far := 2*o.Font.Size + 16
				n := *o
				n.Box = c.balloonAt(o, c.from.Add(image.Pt(far, -far)))
				c.put(&n)
			}
			c.typeNew()
		case o == nil || !c.moved || !o.Bounds().Overlaps(a.pic.Bounds()):
			// A click, or next to the picture: nothing is made.
			a.pic.Cancel()
			c.sel = nil
			c.refresh()
		default:
			a.pic.End()
			a.changed()
		}
	case dragMove, dragHandle:
		c.was = nil
		if a.pic.End() {
			a.changed()
		} else {
			c.refresh()
		}
	case dragMark:
		if r := c.band(); c.moved && r.Dx() > 1 && r.Dy() > 1 {
			c.marquee = r
		}
		c.adorn()
		a.update()
	case dragHide:
		r := c.band()
		restore := waitCursor()
		hidden := c.moved && r.Dx() > 1 && r.Dy() > 1 && a.pic.Hide(r, hidings[a.cfg.Hide])
		restore()
		if hidden {
			a.changed()
		} else {
			c.adorn()
		}
	case dragCanvas:
		invalidate(c.Hwnd())
		if c.moved && a.pic.Resize(c.to.X, c.to.Y, a.color2()) {
			a.changed()
		}
	}
	a.foot.status()
}

// cancelDrag gives up what the mouse does: the picture is as it was when
// its button went down.
func (c *Canvas) cancelDrag() {
	a := c.app
	kind := c.drag
	if kind == dragNone {
		return
	}
	c.drag, c.stroke = dragNone, nil
	procReleaseCapture.Call()
	switch kind {
	case dragStroke:
		c.pic.set(a.pic.Image(), a.pic.Bounds()) // without the line
	case dragCreate:
		a.pic.Cancel()
		c.sel = nil
	case dragMove, dragHandle:
		a.pic.Cancel()
		c.sel, c.was = c.was, nil
	}
	c.refresh()
	invalidate(c.Hwnd())
	a.update()
}

// status is what the bar at the bottom tells of the mouse: where it is on
// the picture, and how large what it works on is.
func (c *Canvas) status() (where, size string) {
	if c.inside || c.drag != dragNone {
		where = fmt.Sprintf("%d, %d px", c.at.X, c.at.Y)
	}
	var r image.Rectangle
	switch {
	case c.drag == dragMark || c.drag == dragHide:
		r = c.band()
	case c.drag == dragCanvas:
		r = image.Rect(0, 0, c.to.X, c.to.Y)
	case c.sel != nil && (c.sel.Kind == paint.Line || c.sel.Kind == paint.Arrow):
		d := c.sel.To.Sub(c.sel.From)
		r = image.Rect(0, 0, max(d.X, -d.X)+1, max(d.Y, -d.Y)+1)
	case c.sel != nil:
		r = c.sel.Box
	default:
		r = c.marquee
	}
	if !r.Empty() {
		size = fmt.Sprintf("%d × %d px", r.Dx(), r.Dy())
	}
	return where, size
}

// ---- painting ----

func (c *Canvas) paint() {
	h := c.Hwnd()
	var ps win.PAINTSTRUCT
	hdcW, err := h.BeginPaint(&ps)
	if err != nil {
		return
	}
	defer h.EndPaint(&ps)
	if ps.RcPaint.Right <= ps.RcPaint.Left || ps.RcPaint.Bottom <= ps.RcPaint.Top {
		return
	}
	buf := newBuffer(uintptr(hdcW), ps.RcPaint)
	c.paintPicture(buf.hdc, ps.RcPaint)
	c.paintMarks(buf.hdc)
	buf.show(uintptr(hdcW))
}

// paintPicture paints a part of the window without the lines and the
// handles: the picture and what is around it.
func (c *Canvas) paintPicture(hdc uintptr, clip win.RECT) {
	fillRect(hdc, &clip, colors.desk)
	if c.pic == nil {
		return
	}
	rc := c.picRect()
	// A line around the picture: it can have the colour of what is
	// around it.
	frame(hdc, inflate(rc, 1), 1, colors.deskLine)
	part := win.RECT{Left: max(rc.Left, clip.Left), Top: max(rc.Top, clip.Top),
		Right: min(rc.Right, clip.Right), Bottom: min(rc.Bottom, clip.Bottom)}
	if part.Right <= part.Left || part.Bottom <= part.Top {
		return
	}
	z := c.scale()
	if z == 100 {
		c.pic.blit(hdc, part.Left, part.Top, win.RECT{Left: part.Left - rc.Left, Top: part.Top - rc.Top,
			Right: part.Right - rc.Left, Bottom: part.Bottom - rc.Top})
		return
	}
	// The pixels of the picture that the part shows, in whole groups that
	// are a whole number of pixels of the screen.
	group := int32(1)
	if z < 100 {
		group = 100 / z
	}
	x0 := (part.Left - rc.Left) * 100 / z / group * group
	y0 := (part.Top - rc.Top) * 100 / z / group * group
	x1 := min(int32(c.pic.w), (((part.Right-rc.Left)*100+z-1)/z+group-1)/group*group)
	y1 := min(int32(c.pic.h), (((part.Bottom-rc.Top)*100+z-1)/z+group-1)/group*group)
	mode := uintptr(3) // COLORONCOLOR: a pixel stays a square
	if z < 100 {
		mode = 4 // HALFTONE: the pixels that become one together
	}
	procSetStretchBltMode.Call(hdc, mode)
	procSetBrushOrgEx.Call(hdc, 0, 0, 0)
	procStretchBlt.Call(hdc, uintptr(rc.Left+x0*z/100), uintptr(rc.Top+y0*z/100), uintptr((x1-x0)*z/100), uintptr((y1-y0)*z/100),
		c.pic.dc, uintptr(x0), uintptr(y0), uintptr(x1-x0), uintptr(y1-y0), srcCopy)
}

// knob paints a handle around a place.
func (c *Canvas) knob(hdc uintptr, at win.POINT) {
	half := c.app.px(3)
	rc := win.RECT{Left: at.X - half, Top: at.Y - half, Right: at.X + half + 1, Bottom: at.Y + half + 1}
	fillRect(hdc, &rc, 0x00FFFFFF)
	frame(hdc, rc, 1, markLine)
}

// dashes paints a line of dashes along a rectangle, black and white so it
// shows on any picture.
func dashes(hdc uintptr, rc win.RECT) {
	if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return
	}
	pen, _, _ := procCreatePen.Call(2, 1, 0) // PS_DOT
	old, _, _ := procSelectObject.Call(hdc, pen)
	procSetBkMode.Call(hdc, 2) // OPAQUE: white between the dashes
	procSetBkColor.Call(hdc, 0x00FFFFFF)
	procMoveToEx.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), 0)
	for _, to := range []win.POINT{{X: rc.Right - 1, Y: rc.Top}, {X: rc.Right - 1, Y: rc.Bottom - 1}, {X: rc.Left, Y: rc.Bottom - 1}, {X: rc.Left, Y: rc.Top}} {
		procLineTo.Call(hdc, uintptr(to.X), uintptr(to.Y))
	}
	procSelectObject.Call(hdc, old)
	procDeleteObject.Call(pen)
}

// paintMarks paints the lines and the handles: of the picture, of the
// object that is selected and of the part that is marked.
func (c *Canvas) paintMarks(hdc uintptr) {
	if c.pic == nil {
		return
	}
	if c.drag == dragCanvas {
		dashes(hdc, c.winRect(image.Rect(0, 0, c.to.X, c.to.Y)))
	}
	if (c.drag == dragNone || c.drag == dragCanvas) && !c.typing() {
		for _, at := range c.edges() {
			c.knob(hdc, at)
		}
	}
	// An object that is being made has no handles yet.
	if o := c.sel; o != nil && c.drag != dragCreate {
		if o.Kind != paint.Line && o.Kind != paint.Arrow {
			around := c.winRect(o.Box)
			if c.typing() {
				// The box that is typed in has room for a letter more.
				around.Right, around.Bottom = max(around.Right, c.text.rect.Right), max(around.Bottom, c.text.rect.Bottom)
			}
			frame(hdc, inflate(around, 1), 1, markLine)
		}
		if !c.typing() {
			for _, p := range o.Handles() {
				c.knob(hdc, c.knobAt(o, p))
			}
		}
	}
	if c.marked() {
		dashes(hdc, c.winRect(c.marquee))
	}
	if c.drag == dragMark || c.drag == dragHide {
		dashes(hdc, c.winRect(c.band()))
	}
}
