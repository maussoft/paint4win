package paint

import (
	"image"
	"image/color"
	"math"
)

// Kind is what an object is.
type Kind int

const (
	Line      Kind = iota // a line from one point to another
	Arrow                 // a line with a head at its end
	Rect                  // a rectangle
	Ellipse               // an ellipse
	Highlight             // a box that colours what is under it, as a marker on paper does
	Text                  // a text
	Callout               // a text in a balloon that points at something
	Step                  // a number in a circle
	Image                 // a picture that was pasted or cut out
)

// Font is the font of a text.
type Font struct {
	Name   string `json:"name"`
	Size   int    `json:"size"` // the height of the letters, in pixels of the picture
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
}

// The sizes that make sense for a line and for a font.
const (
	MaxWidth    = 256
	MaxFontSize = 2048
)

// Object is something that lies on the picture and can be changed for as
// long as it does. An object itself never changes: a change makes another
// object, which takes its place.
type Object struct {
	Kind Kind

	// Box is where a rectangle, an ellipse, a highlight, a step, a pasted
	// picture, a text and the balloon of a callout are. The box of a text
	// and of a balloon follows from the text.
	Box image.Rectangle

	// From and To are the ends of a line and of an arrow, which points at
	// To. Of a callout To is what it points at.
	From, To image.Point

	Ink   color.RGBA // of a line, of a text, of a step and of a highlight
	Fill  color.RGBA // of what is inside a shape and behind a text; none when its alpha is 0
	Width int        // of a line
	Text  string
	Font  Font
	Step  int         // the number of a step
	Pix   *image.RGBA // of a pasted picture, the colours multiplied by the alpha

	// Typing tells that the text is being typed, and is shown by who lets
	// it be typed. It is never in a file.
	Typing bool
}

// boxed tells that an object is where its box is.
func (o *Object) boxed() bool { return o.Kind != Line && o.Kind != Arrow }

// Lettered tells that an object has a text that can be typed.
func (o *Object) Lettered() bool { return o.Kind == Text || o.Kind == Callout }

// with returns the object with a change.
func (o *Object) with(change func(*Object)) *Object {
	n := *o
	change(&n)
	return &n
}

// Moved returns the object at another place.
func (o *Object) Moved(by image.Point) *Object {
	if by == (image.Point{}) {
		return o
	}
	return o.with(func(n *Object) {
		n.Box = n.Box.Add(by)
		n.From, n.To = n.From.Add(by), n.To.Add(by)
	})
}

// headSize returns the length and half the width of the head of an arrow
// of a line width, for an arrow of a length.
func headSize(width int, length float64) (float64, float64) {
	l := math.Min(float64(4*width+6), length)
	return l, l / 2
}

// Bounds returns the rectangle that holds all of an object.
func (o *Object) Bounds() image.Rectangle {
	switch o.Kind {
	case Line, Arrow:
		reach := o.Width/2 + 2
		if o.Kind == Arrow {
			_, half := headSize(o.Width, math.Inf(1))
			reach = max(reach, int(half)+2)
		}
		return span(o.From, o.To).Inset(-reach)
	case Callout:
		tip := image.Rectangle{Min: o.To, Max: o.To.Add(image.Pt(1, 1))}
		return o.Box.Union(tip).Inset(-o.Width - 2)
	}
	return o.Box
}

// span returns the rectangle that has two points in it.
func span(a, b image.Point) image.Rectangle {
	return image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X)+1, max(a.Y, b.Y)+1)
}

// The handles of a box, clockwise from the left top.
const (
	handleLeftTop = iota
	handleTop
	handleRightTop
	handleRight
	handleRightBottom
	handleBottom
	handleLeftBottom
	handleLeft
)

// Handles returns the points where an object is taken hold of to change
// its shape: the ends of a line, the corners and the sides of a box, the
// corners of a step and what a callout points at. A text has none: its
// size follows from its font.
func (o *Object) Handles() []image.Point {
	switch o.Kind {
	case Line, Arrow:
		return []image.Point{o.From, o.To}
	case Text:
		return nil
	case Callout:
		return []image.Point{o.To}
	}
	b := o.Box
	mx, my := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
	all := []image.Point{
		b.Min, {X: mx, Y: b.Min.Y}, {X: b.Max.X, Y: b.Min.Y}, {X: b.Max.X, Y: my},
		b.Max, {X: mx, Y: b.Max.Y}, {X: b.Min.X, Y: b.Max.Y}, {X: b.Min.X, Y: my},
	}
	if o.Kind == Step {
		return []image.Point{all[handleLeftTop], all[handleRightTop], all[handleRightBottom], all[handleLeftBottom]}
	}
	return all
}

// HandleSide tells in which direction a handle of an object goes, for
// the pointer of the mouse: a number from 0 to 7, clockwise from the
// left top as the handles of a box are, or -1 for a handle that goes
// anywhere.
func (o *Object) HandleSide(handle int) int {
	switch o.Kind {
	case Line, Arrow, Text, Callout:
		return -1
	case Step:
		return handle * 2
	}
	return handle
}

// Reshaped returns the object with a handle at another point. With keep
// a box keeps the ratio of its width to its height, and a line turns in
// steps of an eighth of a circle.
func (o *Object) Reshaped(handle int, to image.Point, keep bool) *Object {
	switch o.Kind {
	case Line, Arrow:
		return o.with(func(n *Object) {
			if handle == 0 {
				n.From = to
				if keep {
					n.From = Snap(n.To, to)
				}
			} else {
				n.To = to
				if keep {
					n.To = Snap(n.From, to)
				}
			}
		})
	case Text:
		return o
	case Callout:
		return o.with(func(n *Object) { n.To = to })
	}
	side := o.HandleSide(handle)
	b := o.Box
	// The corner or the side that stays where it is, and the one that
	// goes with the mouse.
	left, top, right, bottom := b.Min.X, b.Min.Y, b.Max.X, b.Max.Y
	switch side {
	case handleLeftTop, handleLeft, handleLeftBottom:
		left = to.X
	case handleRightTop, handleRight, handleRightBottom:
		right = to.X
	}
	switch side {
	case handleLeftTop, handleTop, handleRightTop:
		top = to.Y
	case handleLeftBottom, handleBottom, handleRightBottom:
		bottom = to.Y
	}
	if (keep || o.Kind == Step) && b.Dx() > 0 && b.Dy() > 0 {
		w, h := float64(right-left), float64(bottom-top)
		ratio := float64(b.Dx()) / float64(b.Dy())
		switch side {
		case handleTop, handleBottom: // the height leads, around the middle
			w = math.Abs(h) * ratio
			mid := float64(b.Min.X+b.Max.X) / 2
			left, right = int(math.Round(mid-w/2)), int(math.Round(mid+w/2))
		case handleLeft, handleRight:
			h = math.Abs(w) / ratio
			mid := float64(b.Min.Y+b.Max.Y) / 2
			top, bottom = int(math.Round(mid-h/2)), int(math.Round(mid+h/2))
		default: // a corner: the larger of the two leads
			if math.Abs(w) > math.Abs(h)*ratio {
				h = math.Copysign(math.Abs(w)/ratio, h)
			} else {
				w = math.Copysign(math.Abs(h)*ratio, w)
			}
			if side == handleLeftTop || side == handleLeftBottom {
				left = right - int(math.Round(w))
			} else {
				right = left + int(math.Round(w))
			}
			if side == handleLeftTop || side == handleRightTop {
				top = bottom - int(math.Round(h))
			} else {
				bottom = top + int(math.Round(h))
			}
		}
	}
	box := image.Rect(left, top, right, bottom) // the corners in their order
	if box.Dx() < 1 {
		box.Max.X = box.Min.X + 1
	}
	if box.Dy() < 1 {
		box.Max.Y = box.Min.Y + 1
	}
	return o.with(func(n *Object) { n.Box = box })
}

// Snap returns the point nearest to a point that is level with, right
// above or below, or at half a right angle from another point.
func Snap(from, to image.Point) image.Point {
	dx, dy := float64(to.X-from.X), float64(to.Y-from.Y)
	if dx == 0 && dy == 0 {
		return to
	}
	const eighth = math.Pi / 4
	angle := math.Round(math.Atan2(dy, dx)/eighth) * eighth
	length := math.Hypot(dx, dy)
	if int(math.Round(angle/eighth))%2 != 0 { // slanting: as far across as down
		length = math.Max(math.Abs(dx), math.Abs(dy)) * math.Sqrt2
	}
	return image.Pt(from.X+int(math.Round(length*math.Cos(angle))), from.Y+int(math.Round(length*math.Sin(angle))))
}

// Square returns the point nearest to a point that makes a square with
// another point.
func Square(from, to image.Point) image.Point {
	dx, dy := to.X-from.X, to.Y-from.Y
	side := max(abs(dx), abs(dy))
	return image.Pt(from.X+sign(dx)*side, from.Y+sign(dy)*side)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int) int {
	if v < 0 {
		return -1
	}
	return 1
}

// Between makes an object of a kind between two points, as the mouse
// draws it: a line from the first to the second, or a box with the points
// at two of its corners.
func Between(kind Kind, from, to image.Point) *Object {
	o := &Object{Kind: kind, From: from, To: to}
	if o.boxed() {
		o.Box = span(from, to)
		o.From, o.To = image.Point{}, image.Point{}
	}
	return o
}

// scaled returns the object on a picture that is made fx times as wide
// and fy times as high.
func (o *Object) scaled(fx, fy float64) *Object {
	px := func(p image.Point) image.Point {
		return image.Pt(int(math.Round(float64(p.X)*fx)), int(math.Round(float64(p.Y)*fy)))
	}
	f := math.Sqrt(fx * fy)
	return o.with(func(n *Object) {
		n.From, n.To = px(o.From), px(o.To)
		n.Box = image.Rectangle{Min: px(o.Box.Min), Max: px(o.Box.Max)}
		if n.Box.Dx() < 1 {
			n.Box.Max.X = n.Box.Min.X + 1
		}
		if n.Box.Dy() < 1 {
			n.Box.Max.Y = n.Box.Min.Y + 1
		}
		if o.Width > 0 {
			n.Width = max(1, min(MaxWidth, int(math.Round(float64(o.Width)*f))))
		}
		if o.Font.Size > 0 {
			n.Font.Size = max(1, min(MaxFontSize, int(math.Round(float64(o.Font.Size)*f))))
		}
	})
}

// turned returns the object on a picture of a size that is turned a
// quarter to the right.
func (o *Object) turned(size image.Point) *Object {
	// A pixel at x, y goes to height-1-y, x.
	pt := func(p image.Point) image.Point { return image.Pt(size.Y-1-p.Y, p.X) }
	return o.with(func(n *Object) {
		n.From, n.To = pt(o.From), pt(o.To)
		n.Box = image.Rect(size.Y-o.Box.Max.Y, o.Box.Min.X, size.Y-o.Box.Min.Y, o.Box.Max.X)
		if o.Pix != nil {
			n.Pix = turn(o.Pix)
		}
	})
}

// flipped returns the object on a picture of a size that is mirrored,
// left to right.
func (o *Object) flipped(size image.Point) *Object {
	pt := func(p image.Point) image.Point { return image.Pt(size.X-1-p.X, p.Y) }
	return o.with(func(n *Object) {
		n.From, n.To = pt(o.From), pt(o.To)
		n.Box = image.Rect(size.X-o.Box.Max.X, o.Box.Min.Y, size.X-o.Box.Min.X, o.Box.Max.Y)
		if o.Pix != nil {
			n.Pix = flip(o.Pix)
		}
	})
}

// turn returns pixels a quarter turned to the right.
func turn(img *image.RGBA) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		src := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):]
		for x := 0; x < w; x++ {
			copy(out.Pix[x*out.Stride+(h-1-y)*4:][:4], src[x*4:x*4+4])
		}
	}
	return out
}

// flip returns pixels mirrored, left to right.
func flip(img *image.RGBA) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		src := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):]
		dst := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			copy(dst[(w-1-x)*4:][:4], src[x*4:x*4+4])
		}
	}
	return out
}

// same tells whether two objects are the same but for where they are, and
// how far the second is from the first.
func (o *Object) same(n *Object) (image.Point, bool) {
	by := n.Box.Min.Sub(o.Box.Min)
	if !o.boxed() {
		by = n.From.Sub(o.From)
	}
	m := *o.Moved(by)
	return by, m.Kind == n.Kind && m.Box == n.Box && m.From == n.From && m.To == n.To && m.Ink == n.Ink &&
		m.Fill == n.Fill && m.Width == n.Width && m.Text == n.Text && m.Font == n.Font && m.Step == n.Step &&
		m.Pix == n.Pix && m.Typing == n.Typing
}

// Dark tells that a colour is dark, so that what is written on it is to
// be white.
func Dark(c color.RGBA) bool {
	return 299*int(c.R)+587*int(c.G)+114*int(c.B) < 150*1000
}
