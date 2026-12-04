//go:build windows

package ui

// The clipboard. What is copied goes on it as a bitmap, which every
// program pastes, and an object also as the object that it is, which
// paint4win pastes as one: in the same picture or in another window.

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// cfObject is the format of an object of paint4win on the clipboard, and
// cfPNG that of a PNG file, which browsers and other programs put there
// with the gaps that a bitmap cannot have.
var cfObject, cfPNG uintptr

func clipboardFormat(name string) uintptr {
	f, _, _ := procRegisterClipboardFmtW.Call(uintptr(unsafe.Pointer(utf16Ptr(name))))
	return f
}

func initClipboard() {
	cfObject, cfPNG = clipboardFormat("paint4win object"), clipboardFormat("PNG")
}

func clipboardHas(format uintptr) bool {
	if format == 0 {
		return false
	}
	r, _, _ := procIsClipboardAvailable.Call(format)
	return r != 0
}

// canPaste tells that the clipboard has something that can be pasted.
func canPaste() bool {
	return clipboardHas(cfObject) || clipboardHas(cfPNG) || clipboardHas(cfDIB) || clipboardHas(cfUnicodeText)
}

// clipboardData returns what the clipboard has in a format, nil when it
// has nothing in it.
func clipboardData(owner win.HWND, format uintptr) []byte {
	if !clipboardHas(format) {
		return nil
	}
	if ok, _, _ := procOpenClipboard.Call(uintptr(owner)); ok == 0 {
		return nil
	}
	defer procCloseClipboard.Call()
	mem, _, _ := procGetClipboardData.Call(format)
	if mem == 0 {
		return nil
	}
	n, _, _ := procGlobalSize.Call(mem)
	p, _, _ := procGlobalLock.Call(mem)
	if p == 0 || n == 0 || n > maxFile {
		return nil
	}
	defer procGlobalUnlock.Call(mem)
	out := make([]byte, n)
	copy(out, unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n))
	return out
}

// clipboardText returns the text on the clipboard.
func clipboardText(owner win.HWND) string {
	data := clipboardData(owner, cfUnicodeText)
	u := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		c := uint16(data[i]) | uint16(data[i+1])<<8
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

// clip is something for the clipboard, in a format.
type clip struct {
	format uintptr
	data   []byte
}

// setClipboard puts things on the clipboard, in the place of what was on
// it.
func setClipboard(owner win.HWND, clips []clip) error {
	if ok, _, _ := procOpenClipboard.Call(uintptr(owner)); ok == 0 {
		return errors.New("The clipboard is in use by another program.")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	for _, c := range clips {
		if c.format == 0 || len(c.data) == 0 {
			continue
		}
		mem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(c.data)))
		if mem == 0 {
			return errors.New("There is not enough memory.")
		}
		p, _, _ := procGlobalLock.Call(mem)
		if p == 0 {
			procGlobalFree.Call(mem)
			return errors.New("There is not enough memory.")
		}
		copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), len(c.data)), c.data)
		procGlobalUnlock.Call(mem)
		// The clipboard owns the memory from here on, unless it refuses it.
		if h, _, _ := procSetClipboardData.Call(c.format, mem); h == 0 {
			procGlobalFree.Call(mem)
			return errors.New("The clipboard did not take the picture.")
		}
	}
	return nil
}

// copy puts on the clipboard what is selected: an object, or the part of
// the picture that is marked. Without those it is all of the picture.
func (a *App) copy() bool {
	v := a.view
	part := a.pic.Bounds()
	var clips []clip
	switch o := v.selected(); {
	case o != nil:
		n := *o
		n.Typing = false
		clips = append(clips, clip{cfObject, paint.Pack(&n)})
		part = o.Bounds().Intersect(part) // as it shows, for other programs
	case v.marked():
		part = v.marquee
	}
	return a.copyPart(part, clips)
}

// copyPicture puts all of the picture on the clipboard, whatever is
// selected: as it shows, without the objects.
func (a *App) copyPicture() bool { return a.copyPart(a.pic.Bounds(), nil) }

// copyPart puts a part of the picture on the clipboard as a bitmap, after
// what else goes there. It reports whether that worked.
func (a *App) copyPart(part image.Rectangle, clips []clip) bool {
	restore := waitCursor()
	if !part.Empty() {
		clips = append(clips, clip{cfDIB, paint.DIB(a.pic.Image().SubImage(part).(*image.RGBA))})
	}
	err := setClipboard(a.wnd.Hwnd(), clips)
	restore()
	if err != nil {
		a.wnd.Hwnd().MessageBox("Cannot copy.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
		return false
	}
	return true
}

// cut copies what is selected and takes it off the picture.
func (a *App) cut() {
	if (a.view.selected() != nil || a.view.marked()) && a.copy() {
		a.view.delete()
	}
}

// paste lays on the picture what is on the clipboard: an object of
// paint4win as that object, a picture as an object that can be moved and
// made larger or smaller, and a text as a text.
func (a *App) paste() {
	h := a.wnd.Hwnd()
	a.view.settle()
	if data := clipboardData(h, cfObject); data != nil {
		if o := paint.Unpack(data); o != nil {
			a.pasteObject(o)
			return
		}
	}
	restore := waitCursor()
	var img *image.RGBA
	var err error
	if data := clipboardData(h, cfPNG); data != nil {
		if cfg, e := png.DecodeConfig(bytes.NewReader(data)); e == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width*cfg.Height <= paint.MaxPixels {
			if src, e := png.Decode(bytes.NewReader(data)); e == nil {
				img = image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
				draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
			}
		}
	}
	if img == nil {
		if data := clipboardData(h, cfDIB); data != nil {
			img, err = paint.FromDIB(data)
		}
	}
	restore()
	switch {
	case img != nil:
		a.pasteImage(img)
	case err != nil:
		h.MessageBox("Cannot paste.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
	default:
		if text := clipboardText(h); strings.TrimSpace(text) != "" {
			a.pasteText(text)
		}
	}
}

// pasteAt is where something that is pasted goes: at the left top of what
// the window shows of the picture, a little in.
func (a *App) pasteAt() image.Point {
	return a.view.corner().Add(image.Pt(10, 10))
}

// lay puts an object that is pasted on the picture and selects it, under
// the tool that moves it.
func (a *App) lay(o *paint.Object) {
	a.setTool(toolSelect)
	a.view.choose(a.pic.Add(o))
	a.changed()
}

// pasteObject pastes an object where it was copied, when the window shows
// that place and nothing like it is there.
func (a *App) pasteObject(o *paint.Object) {
	v := a.view
	if o.Kind == paint.Step {
		o.Step = 0 // the next number
	}
	w, h := v.room()
	shown := image.Rectangle{Min: v.corner(), Max: v.toPic(win.POINT{X: w, Y: h})}.Intersect(a.pic.Bounds())
	if !o.Bounds().Overlaps(shown) {
		o = o.Moved(a.pasteAt().Sub(o.Bounds().Min))
	}
	for again := true; again; {
		again = false
		for _, other := range a.pic.Objects() {
			if other.Kind == o.Kind && other.Bounds().Min == o.Bounds().Min {
				o, again = o.Moved(image.Pt(10, 10)), true
			}
		}
	}
	a.lay(o)
}

// pasteImage pastes a picture. A new picture on which nothing was done
// yet becomes what is pasted. On another one it is an object, and the
// picture grows when it does not fit.
func (a *App) pasteImage(img *image.RGBA) {
	if a.untouched() {
		a.setPicture(paint.New(img, a.typer), "")
		a.dirty = true
		return
	}
	a.setTool(toolSelect)
	at := a.view.corner()
	box := image.Rectangle{Min: at, Max: at.Add(img.Rect.Size())}
	a.pic.Begin()
	if size := a.pic.Bounds().Size(); box.Max.X > size.X || box.Max.Y > size.Y {
		a.pic.Resize(max(size.X, box.Max.X), max(size.Y, box.Max.Y), a.color2())
	}
	i := a.pic.Add(&paint.Object{Kind: paint.Image, Box: box, Pix: img})
	a.pic.End()
	a.view.choose(i)
	a.changed()
}

// pasteText pastes a text as a text.
func (a *App) pasteText(text string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.TrimRight(strings.ReplaceAll(text, "\t", "    "), " \n")
	if r := []rune(text); len(r) > maxTyped {
		text = string(r[:maxTyped])
	}
	at := a.pasteAt()
	o := a.style(&paint.Object{Kind: paint.Text, Text: text, Box: image.Rectangle{Min: at, Max: at}}, false)
	a.lay(o)
}
