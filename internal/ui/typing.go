//go:build windows

package ui

// Typing the text of a text or a callout, on the picture where it is. The
// letters are typed in a text box of Windows without a border that lies
// where the object has them. Meanwhile the picture draws the object
// without its letters, and the box shows what is behind them.

import (
	"image"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	editId = 100 // of the text box in the window of the picture

	enChange     = 0x0300
	emSetSel     = co.WM(0x00B1)
	emLineScroll = co.WM(0x00B6)
	emLimitText  = co.WM(0x00C5)
	emSetMargins = co.WM(0x00D3)
	wmCut        = co.WM(0x0300)
	wmCopy       = co.WM(0x0301)
	wmPaste      = co.WM(0x0302)
	wmClear      = co.WM(0x0303)
	wmUndo       = co.WM(0x0304)

	// maxTyped is how many letters a text can have.
	maxTyped = 4000
)

// typing is the text box, and the text that is typed in it.
type typing struct {
	edit win.HWND
	on   bool          // a text is being typed
	was  *paint.Object // the object as it was before, nil for one that is new

	font     uintptr    // of the box
	fontOf   paint.Font // the font of the object that it is made for
	fontSize int        // and its height as the picture shows it
	back     uintptr    // a brush of what the picture shows behind the letters
	rect     win.RECT   // where the box is in the window
	setting  bool       // the box is given its text, which is no typing
}

func (t *typing) free() {
	deleteObject(t.font)
	deleteObject(t.back)
	t.font, t.back = 0, 0
}

// createEdit makes the text box, which is hidden until a text is typed.
func (c *Canvas) createEdit() {
	hInst, _ := c.Hwnd().HInstance()
	const style = 0x0004 | 0x0040 | 0x0080 | 0x1000 // ES_MULTILINE | ES_AUTOVSCROLL | ES_AUTOHSCROLL | ES_WANTRETURN
	h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))), 0,
		uintptr(co.WS_CHILD)|style, 0, 0, 10, 10, uintptr(c.Hwnd()), editId, uintptr(hInst), 0)
	c.text.edit = win.HWND(h)
	send(c.text.edit, emLimitText, maxTyped, 0)
}

func (c *Canvas) editEvents() {
	on := c.ctl.On()
	on.WmCommand(editId, co.CMD(enChange), c.retype)
	// The letters have the colour of the object, on what the picture
	// shows behind them.
	on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
		hdc := uintptr(p.Hdc())
		ink := uint32(0)
		if o := c.sel; o != nil {
			ink = colorRef(o.Ink.R, o.Ink.G, o.Ink.B)
		}
		procSetTextColor.Call(hdc, uintptr(ink))
		procSetBkMode.Call(hdc, 1) // TRANSPARENT
		if c.text.back == 0 {
			return win.HBRUSH(solidBrush(0x00FFFFFF))
		}
		return win.HBRUSH(c.text.back)
	})
}

// typing tells that a text is being typed.
func (c *Canvas) typing() bool { return c.text.on }

// typed passes a command on to the text that is being typed, and reports
// whether it is one for the text.
func (c *Canvas) typed(id uint16) bool {
	edit := c.text.edit
	switch id {
	case cmdUndo:
		send(edit, wmUndo, 0, 0)
	case cmdCut:
		send(edit, wmCut, 0, 0)
	case cmdCopy:
		send(edit, wmCopy, 0, 0)
	case cmdPaste:
		send(edit, wmPaste, 0, 0)
	case cmdDelete:
		send(edit, wmClear, 0, 0)
	case cmdSelectAll:
		send(edit, emSetSel, 0, ^uintptr(0))
	case cmdRedo, cmdEditText:
	default:
		return false
	}
	return true
}

// editText lets the text of the object that is selected be typed.
func (c *Canvas) editText() { c.startTyping() }

func (c *Canvas) startTyping() {
	o := c.selected()
	if o == nil || !o.Lettered() || c.typing() || c.text.edit == 0 {
		return
	}
	c.cancelDrag()
	c.app.pic.Begin()
	n := *o
	n.Typing = true
	c.put(&n)
	c.text.was = o
	c.openEdit()
}

// newText makes a text at a place and lets it be typed.
func (c *Canvas) newText(at image.Point) {
	a := c.app
	if c.text.edit == 0 {
		return
	}
	c.unmark()
	o := a.style(&paint.Object{Kind: paint.Text}, false)
	o.Typing = true
	// The line that is typed is level with the mouse.
	line := a.typer.Size(o.Font, " ").Y
	min := at.Sub(o.TextAt()).Sub(image.Pt(0, line/2))
	o.Box = image.Rectangle{Min: min, Max: min}
	a.pic.Begin()
	c.sel = a.pic.Object(a.pic.Add(o))
	c.typeNew()
}

// typeNew lets the text be typed of an object that was just made, in the
// step that made it.
func (c *Canvas) typeNew() {
	c.text.was = nil
	c.refresh()
	c.openEdit()
}

// openEdit shows the text box with the text of the object that is
// selected.
func (c *Canvas) openEdit() {
	t := &c.text
	o := c.sel
	if o == nil || t.edit == 0 {
		return
	}
	t.on = true
	text := strings.ReplaceAll(o.Text, "\n", "\r\n")
	t.setting = true
	t.edit.SetWindowText(text)
	t.setting = false
	c.placeEdit()
	t.edit.ShowWindow(co.SW_SHOW)
	t.edit.SetFocus()
	end := uintptr(len(utf16.Encode([]rune(text))))
	send(t.edit, emSetSel, end, end)
	c.adorn()
	invalidate(c.Hwnd())
	c.app.update()
}

// placeEdit puts the text box where the object has its letters, with the
// font of the object at the size that the picture shows.
func (c *Canvas) placeEdit() {
	t := &c.text
	o := c.sel
	if !t.on || o == nil {
		return
	}
	z := int(c.scale())
	height := max(1, o.Font.Size*z/100)
	if t.font == 0 || t.fontOf != o.Font || t.fontSize != height {
		font := fontOf(o.Font, height)
		send(t.edit, co.WM_SETFONT, font, 0)
		deleteObject(t.font)
		t.font, t.fontOf, t.fontSize = font, o.Font, height
		send(t.edit, emSetMargins, 3, 0) // EC_LEFTMARGIN | EC_RIGHTMARGIN: none
	}
	text := o.Text
	if text == "" {
		text = " "
	}
	size := c.app.typer.Size(o.Font, text)
	at := c.toWin(o.TextAt())
	// Room for a letter more, so the next one does not make the box
	// scroll before it is made wider.
	w, h := int32(size.X*z/100+height), int32(size.Y*z/100+height/4+2)
	c.backdrop(at, w, h)
	invalidateRect(c.Hwnd(), inflate(t.rect, 2))
	t.rect = win.RECT{Left: at.X, Top: at.Y, Right: at.X + w, Bottom: at.Y + h}
	invalidateRect(c.Hwnd(), inflate(t.rect, 2))
	move(t.edit, at.X, at.Y, w, h)
	send(t.edit, emLineScroll, ^uintptr(9999), ^uintptr(9999)) // back to the left top
	procInvalidateRect.Call(uintptr(t.edit), 0, 1)
}

// backdrop makes the brush that the text box paints behind its letters
// with: what the window shows at a place, without the box.
func (c *Canvas) backdrop(at win.POINT, w, h int32) {
	t := &c.text
	hdcW, err := c.Hwnd().GetDC()
	if err != nil {
		return
	}
	defer c.Hwnd().ReleaseDC(hdcW)
	dc, _, _ := procCreateCompatibleDC.Call(uintptr(hdcW))
	bmp, _, _ := procCreateCompatibleBmp.Call(uintptr(hdcW), uintptr(max(w, 1)), uintptr(max(h, 1)))
	if dc == 0 || bmp == 0 {
		deleteObject(bmp)
		if dc != 0 {
			procDeleteDC.Call(dc)
		}
		return
	}
	old, _, _ := procSelectObject.Call(dc, bmp)
	procSetViewportOrgEx.Call(dc, uintptr(-at.X), uintptr(-at.Y), 0)
	c.paintPicture(dc, win.RECT{Left: at.X, Top: at.Y, Right: at.X + w, Bottom: at.Y + h})
	procSetViewportOrgEx.Call(dc, 0, 0, 0)
	procSelectObject.Call(dc, old)
	brush, _, _ := procCreatePatternBrush.Call(bmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(dc)
	if brush != 0 {
		deleteObject(t.back)
		t.back = brush
	}
}

// typedText is the text in the text box, with the ends of its lines as
// the picture has them.
func (c *Canvas) typedText() string {
	s, _ := c.text.edit.GetWindowText()
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\t", "    ")
}

// retype gives the object the text that was typed so far: its box grows
// and shrinks with it.
func (c *Canvas) retype() {
	t := &c.text
	o := c.selected()
	if !t.on || t.setting || o == nil {
		return
	}
	text := c.typedText()
	if text == o.Text {
		return
	}
	n := *o
	n.Text = text
	c.put(&n)
	c.placeEdit()
}

// closeEdit hides the text box.
func (c *Canvas) closeEdit() {
	t := &c.text
	if !t.on {
		return
	}
	t.on, t.was = false, nil
	if focus, _, _ := procGetFocus.Call(); win.HWND(focus) == t.edit {
		c.Hwnd().SetFocus()
	}
	t.edit.ShowWindow(co.SW_HIDE)
}

// endTyping ends the typing of a text: the object has it from now on. A
// text of nothing is no object.
func (c *Canvas) endTyping() {
	a := c.app
	if !c.typing() {
		return
	}
	text, was := strings.TrimRight(c.typedText(), " \n"), c.text.was
	c.closeEdit()
	o, i := c.selected(), c.index()
	changed := false
	switch {
	case o == nil:
		a.pic.Cancel()
	case strings.TrimSpace(text) == "" && was == nil:
		a.pic.Cancel() // it was never there
		c.sel = nil
	case strings.TrimSpace(text) == "":
		c.sel = nil
		a.pic.Delete(i)
		changed = a.pic.End()
	default:
		n := *o
		n.Typing, n.Text = false, text
		if was != nil && n == *was {
			a.pic.Cancel() // nothing was typed
			c.sel = was
			break
		}
		a.pic.Set(i, &n)
		c.sel = a.pic.Object(i)
		changed = a.pic.End()
	}
	invalidate(c.Hwnd())
	if changed {
		a.changed()
	} else {
		c.refresh()
		a.update()
	}
}
