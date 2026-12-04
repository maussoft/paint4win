package paint

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// Typesetter draws text. The window does it with the fonts of Windows.
type Typesetter interface {
	// Size returns the width and the height of a text, which can have
	// more than one line, in pixels.
	Size(f Font, text string) image.Point
	// Draw returns how much of every pixel the text covers, in a
	// rectangle of the size that Size gives.
	Draw(f Font, text string) *image.Alpha
}

// sprite is an object as it is drawn: its pixels at their place on the
// picture, the colours multiplied by the alpha. No more of it is drawn
// than is on the picture.
type sprite struct {
	img   *image.RGBA // nil for a highlight, which colours what is under it
	whole bool        // all of the object is on the picture
	rough bool        // a pasted picture that was made larger or smaller in a hurry
}

type pt struct{ x, y float64 }

// middle is the middle of a pixel.
func middle(p image.Point) pt { return pt{float64(p.X) + 0.5, float64(p.Y) + 0.5} }

// sheet is what a sprite is drawn on.
type sheet struct {
	img *image.RGBA
	z   *vector.Rasterizer
}

func newSheet(r image.Rectangle) *sheet {
	return &sheet{img: image.NewRGBA(r), z: vector.NewRasterizer(r.Dx(), r.Dy())}
}

// polygon adds a shape between points. With hole it takes away from the
// shapes that it is in.
func (s *sheet) polygon(pts []pt, hole bool) {
	if len(pts) < 3 {
		return
	}
	area := 0.0
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		area += p.x*q.y - q.x*p.y
	}
	ox, oy := float64(s.img.Rect.Min.X), float64(s.img.Rect.Min.Y)
	at := func(i int) (float32, float32) {
		if (area < 0) != hole { // the other way around
			i = len(pts) - 1 - i
		}
		return float32(pts[i].x - ox), float32(pts[i].y - oy)
	}
	x, y := at(0)
	s.z.MoveTo(x, y)
	for i := 1; i < len(pts); i++ {
		x, y = at(i)
		s.z.LineTo(x, y)
	}
	s.z.ClosePath()
}

// ink draws the shapes that were added in a colour, over what is there.
func (s *sheet) ink(c color.RGBA) {
	s.z.DrawOp = draw.Over
	s.z.Draw(s.img, s.img.Rect, image.NewUniform(c), image.Point{})
	s.z.Reset(s.img.Rect.Dx(), s.img.Rect.Dy())
}

// oval returns the points of an ellipse.
func oval(cx, cy, rx, ry float64) []pt {
	n := max(12, min(360, int(math.Max(rx, ry))+8))
	pts := make([]pt, n)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / float64(n)
		pts[i] = pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)}
	}
	return pts
}

// stroke returns the shape of a line of a width between two points. Its
// ends are round, or square for a line that is too thin for that.
func stroke(a, b pt, width float64) []pt {
	r := width / 2
	dx, dy := b.x-a.x, b.y-a.y
	length := math.Hypot(dx, dy)
	if length == 0 {
		if width <= 2 {
			return []pt{{a.x - r, a.y - r}, {a.x + r, a.y - r}, {a.x + r, a.y + r}, {a.x - r, a.y + r}}
		}
		return oval(a.x, a.y, r, r)
	}
	ux, uy := dx/length, dy/length
	nx, ny := -uy*r, ux*r
	if width <= 2 {
		a, b = pt{a.x - ux*r, a.y - uy*r}, pt{b.x + ux*r, b.y + uy*r}
		return []pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}
	}
	n := max(4, min(24, int(r*1.5)+3))
	pts := make([]pt, 0, 2*n+2)
	for i := 0; i <= n; i++ { // around b
		sin, cos := math.Sincos(math.Pi * float64(i) / float64(n))
		pts = append(pts, pt{b.x + cos*nx + sin*ux*r, b.y + cos*ny + sin*uy*r})
	}
	for i := 0; i <= n; i++ { // around a
		sin, cos := math.Sincos(math.Pi * (1 + float64(i)/float64(n)))
		pts = append(pts, pt{a.x + cos*nx + sin*ux*r, a.y + cos*ny + sin*uy*r})
	}
	return pts
}

// balloon returns the outline of the balloon of a callout, with the tail
// that points at what it is about. The line around it has its middle on
// the outline, and its outside on the box.
func balloon(o *Object) []pt {
	w := float64(o.Width)
	l, t := float64(o.Box.Min.X)+w/2, float64(o.Box.Min.Y)+w/2
	r, b := float64(o.Box.Max.X)-w/2, float64(o.Box.Max.Y)-w/2
	if r-l < 2 || b-t < 2 {
		return []pt{{l, t}, {r, t}, {r, b}, {l, b}}
	}
	rad := math.Min(float64(o.Font.Size)/2, math.Min(r-l, b-t)/2)
	tip := middle(o.To)
	cx, cy := (l+r)/2, (t+b)/2
	const top, right, bottom, left = 0, 1, 2, 3
	side := -1
	if tip.x < l || tip.x > r || tip.y < t || tip.y > b {
		dx, dy := tip.x-cx, tip.y-cy
		switch {
		case math.Abs(dx)*(b-t) > math.Abs(dy)*(r-l) && dx > 0:
			side = right
		case math.Abs(dx)*(b-t) > math.Abs(dy)*(r-l):
			side = left
		case dy > 0:
			side = bottom
		default:
			side = top
		}
	}
	// The tail stands on a side, between its corners and as near to what
	// it points at as it can.
	foot := func(from, to, want float64) (float64, float64) {
		half := math.Min(float64(o.Font.Size)*0.4+w, (to-from)/2-rad)
		if half < 1 {
			half = math.Min(1, (to-from)/2)
		}
		mid := math.Max(from+rad+half, math.Min(to-rad-half, want))
		return mid - half, mid + half
	}
	var pts []pt
	corner := func(x, y, from float64) {
		n := max(3, int(rad/2)+2)
		for i := 0; i <= n; i++ {
			sin, cos := math.Sincos(from + math.Pi/2*float64(i)/float64(n))
			pts = append(pts, pt{x + rad*cos, y + rad*sin})
		}
	}
	if side == top {
		a, c := foot(l, r, tip.x)
		pts = append(pts, pt{a, t}, tip, pt{c, t})
	}
	corner(r-rad, t+rad, -math.Pi/2)
	if side == right {
		a, c := foot(t, b, tip.y)
		pts = append(pts, pt{r, a}, tip, pt{r, c})
	}
	corner(r-rad, b-rad, 0)
	if side == bottom {
		a, c := foot(l, r, tip.x)
		pts = append(pts, pt{c, b}, tip, pt{a, b})
	}
	corner(l+rad, b-rad, math.Pi/2)
	if side == left {
		a, c := foot(t, b, tip.y)
		pts = append(pts, pt{l, c}, tip, pt{l, a})
	}
	corner(l+rad, t+rad, math.Pi)
	return pts
}

// pad is the room between the edge of the box of a text and its letters.
func (o *Object) pad() image.Point {
	if o.Kind == Callout {
		return image.Pt(o.Font.Size/2+o.Width, o.Font.Size/3+o.Width)
	}
	return image.Pt(max(2, o.Font.Size/4), max(1, o.Font.Size/8))
}

// TextAt returns where the left top of the letters of an object is.
func (o *Object) TextAt() image.Point { return o.Box.Min.Add(o.pad()) }

// fit returns an object with the box that its text needs.
func (p *Picture) fit(o *Object) *Object {
	if !o.Lettered() {
		return o
	}
	text := o.Text
	if text == "" {
		text = " " // the height of a line
	}
	size := image.Pt(o.Font.Size/2*len(text), o.Font.Size)
	if p.Type != nil {
		size = p.Type.Size(o.Font, text)
	}
	pad := o.pad()
	box := image.Rectangle{Min: o.Box.Min, Max: o.Box.Min.Add(size).Add(pad).Add(pad)}
	if box == o.Box {
		return o
	}
	return o.with(func(n *Object) { n.Box = box })
}

// letters draws a text in a colour with its left top at a point.
func (p *Picture) letters(dst *image.RGBA, f Font, text string, at image.Point, c color.RGBA) {
	if p.Type == nil || text == "" {
		return
	}
	mask := p.Type.Draw(f, text)
	if mask == nil {
		return
	}
	r := mask.Rect.Sub(mask.Rect.Min).Add(at)
	draw.DrawMask(dst, r, image.NewUniform(c), image.Point{}, mask, mask.Rect.Min, draw.Over)
}

// stepFont is the font of the number of a step in a box.
func stepFont(o *Object) Font {
	return Font{Name: o.Font.Name, Size: max(6, o.Box.Dy()*11/20), Bold: true}
}

// render draws an object.
func (p *Picture) render(o *Object) *sprite {
	bounds := o.Bounds()
	r := bounds.Intersect(p.base.Rect)
	sp := &sprite{whole: bounds.In(p.base.Rect)}
	if r.Empty() || o.Kind == Highlight {
		return sp
	}
	if o.Kind == Image {
		if o.Pix == nil {
			return sp
		}
		if o.Box.Size() == o.Pix.Rect.Size() {
			// As it is: the same pixels, at the place of the box.
			sp.img = &image.RGBA{Pix: o.Pix.Pix, Stride: o.Pix.Stride, Rect: o.Box}
			return sp
		}
		sp.img = image.NewRGBA(r)
		if p.depth > 0 {
			// While the mouse pulls at it.
			sp.rough = true
			xdraw.ApproxBiLinear.Scale(sp.img, o.Box, o.Pix, o.Pix.Rect, xdraw.Src, nil)
		} else {
			xdraw.CatmullRom.Scale(sp.img, o.Box, o.Pix, o.Pix.Rect, xdraw.Src, nil)
		}
		return sp
	}
	s := newSheet(r)
	sp.img = s.img
	w := float64(max(o.Width, 1))
	box := o.Box
	l, t, rt, b := float64(box.Min.X), float64(box.Min.Y), float64(box.Max.X), float64(box.Max.Y)
	switch o.Kind {
	case Line:
		s.polygon(stroke(middle(o.From), middle(o.To), w), false)
		s.ink(o.Ink)
	case Arrow:
		from, to := middle(o.From), middle(o.To)
		length := math.Hypot(to.x-from.x, to.y-from.y)
		if length == 0 {
			s.polygon(stroke(from, to, w), false)
			s.ink(o.Ink)
			break
		}
		ux, uy := (to.x-from.x)/length, (to.y-from.y)/length
		head, half := headSize(o.Width, length)
		// The head is a little hollow at the back, where the line ends.
		back := pt{to.x - ux*head, to.y - uy*head}
		notch := pt{to.x - ux*head*0.8, to.y - uy*head*0.8}
		if length > head {
			s.polygon(stroke(from, notch, w), false)
		}
		s.polygon([]pt{to, {back.x - uy*half, back.y + ux*half}, notch, {back.x + uy*half, back.y - ux*half}}, false)
		s.ink(o.Ink)
	case Rect:
		if w*2 >= math.Min(rt-l, b-t) { // no room for an inside
			s.polygon([]pt{{l, t}, {rt, t}, {rt, b}, {l, b}}, false)
			s.ink(o.Ink)
			break
		}
		inside := []pt{{l + w, t + w}, {rt - w, t + w}, {rt - w, b - w}, {l + w, b - w}}
		if o.Fill.A != 0 {
			s.polygon(inside, false)
			s.ink(o.Fill)
		}
		s.polygon([]pt{{l, t}, {rt, t}, {rt, b}, {l, b}}, false)
		s.polygon(inside, true)
		s.ink(o.Ink)
	case Ellipse:
		cx, cy, rx, ry := (l+rt)/2, (t+b)/2, (rt-l)/2, (b-t)/2
		if w >= math.Min(rx, ry) {
			s.polygon(oval(cx, cy, rx, ry), false)
			s.ink(o.Ink)
			break
		}
		if o.Fill.A != 0 {
			s.polygon(oval(cx, cy, rx-w/2, ry-w/2), false)
			s.ink(o.Fill)
		}
		s.polygon(oval(cx, cy, rx, ry), false)
		s.polygon(oval(cx, cy, rx-w, ry-w), true)
		s.ink(o.Ink)
	case Text:
		if o.Fill.A != 0 {
			s.polygon([]pt{{l, t}, {rt, t}, {rt, b}, {l, b}}, false)
			s.ink(o.Fill)
		}
		if !o.Typing {
			p.letters(s.img, o.Font, o.Text, box.Min.Add(o.pad()), o.Ink)
		}
	case Callout:
		outline := balloon(o)
		if o.Fill.A != 0 {
			s.polygon(outline, false)
			s.ink(o.Fill)
		}
		for i, a := range outline {
			s.polygon(stroke(a, outline[(i+1)%len(outline)], math.Max(w, 2.01)), false) // round where they meet
		}
		s.ink(o.Ink)
		if !o.Typing {
			p.letters(s.img, o.Font, o.Text, box.Min.Add(o.pad()), o.Ink)
		}
	case Step:
		s.polygon(oval((l+rt)/2, (t+b)/2, (rt-l)/2, (b-t)/2), false)
		s.ink(o.Ink)
		number := color.RGBA{0, 0, 0, 0xFF}
		if Dark(o.Ink) {
			number = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
		}
		if p.Type != nil {
			f, text := stepFont(o), strconv.Itoa(o.Step)
			size := p.Type.Size(f, text)
			p.letters(s.img, f, text, image.Pt((box.Min.X+box.Max.X-size.X)/2, (box.Min.Y+box.Max.Y-size.Y)/2), number)
		}
	}
	return sp
}

// sprite returns an object as it is drawn, which is kept for the next
// time.
func (p *Picture) sprite(o *Object) *sprite {
	sp, ok := p.sprites[o]
	if !ok {
		sp = p.render(o)
		p.sprites[o] = sp
	}
	return sp
}

// carry gives an object that is another one at another place the sprite
// of that one, when it has one that is good for it.
func (p *Picture) carry(from, to *Object) {
	sp, ok := p.sprites[from]
	if !ok || !sp.whole || sp.img == nil || !to.Bounds().In(p.base.Rect) {
		return
	}
	if by, same := from.same(to); same {
		p.sprites[to] = &sprite{img: &image.RGBA{Pix: sp.img.Pix, Stride: sp.img.Stride, Rect: sp.img.Rect.Add(by)},
			whole: true, rough: sp.rough}
	}
}

// compose draws a part of the picture as it shows: the pixels and the
// objects on them, the first one first.
func (p *Picture) compose(dst *image.RGBA, r image.Rectangle) {
	r = r.Intersect(p.base.Rect)
	if r.Empty() {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(dst.Pix[dst.PixOffset(r.Min.X, y):dst.PixOffset(r.Max.X, y)], p.base.Pix[p.base.PixOffset(r.Min.X, y):])
	}
	for _, o := range p.objects {
		if o.Bounds().Overlaps(r) {
			p.lay(dst, o, r)
		}
	}
}

// lay draws an object on pixels that have no gaps, within a rectangle.
func (p *Picture) lay(dst *image.RGBA, o *Object, r image.Rectangle) {
	if o.Kind == Highlight {
		r = r.Intersect(o.Box).Intersect(dst.Rect)
		ink := [3]int{int(o.Ink.R), int(o.Ink.G), int(o.Ink.B)}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			row := dst.Pix[dst.PixOffset(r.Min.X, y):dst.PixOffset(r.Max.X, y)]
			for i := 0; i+3 < len(row); i += 4 {
				row[i] = uint8(int(row[i]) * ink[0] / 255)
				row[i+1] = uint8(int(row[i+1]) * ink[1] / 255)
				row[i+2] = uint8(int(row[i+2]) * ink[2] / 255)
			}
		}
		return
	}
	src := p.sprite(o).img
	if src == nil {
		return
	}
	r = r.Intersect(src.Rect).Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := src.Pix[src.PixOffset(r.Min.X, y):src.PixOffset(r.Max.X, y)]
		to := dst.Pix[dst.PixOffset(r.Min.X, y):]
		for i := 0; i+3 < len(from); i += 4 {
			switch a := int(from[i+3]); a {
			case 0:
			case 255:
				to[i], to[i+1], to[i+2] = from[i], from[i+1], from[i+2]
			default:
				rest := 255 - a
				to[i] = uint8(int(from[i]) + (int(to[i])*rest+127)/255)
				to[i+1] = uint8(int(from[i+1]) + (int(to[i+1])*rest+127)/255)
				to[i+2] = uint8(int(from[i+2]) + (int(to[i+2])*rest+127)/255)
			}
		}
	}
}

// covers tells whether an object draws on a pixel.
func (p *Picture) covers(o *Object, x, y int) bool {
	if o.Kind == Highlight {
		return image.Pt(x, y).In(o.Box)
	}
	img := p.sprite(o).img
	return img != nil && image.Pt(x, y).In(img.Rect) && img.Pix[img.PixOffset(x, y)+3] != 0
}

// overlap tells whether two objects draw on the same pixel somewhere.
func (p *Picture) overlap(a, b *Object) bool {
	r := a.Bounds().Intersect(b.Bounds()).Intersect(p.base.Rect)
	if r.Empty() {
		return false
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if p.covers(a, x, y) && p.covers(b, x, y) {
				return true
			}
		}
	}
	return false
}

// ObjectAt returns the number of the object at a point, or within reach
// pixels of it, and -1 for none. Of objects that are over each other it
// is the one on top. A text and a pasted picture are their whole box, and
// a shape is where it is drawn: a rectangle without a fill is its line
// only, so what is inside it can be taken hold of.
func (p *Picture) ObjectAt(at image.Point, reach int) int {
	near := image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}.Inset(-reach)
	for i := len(p.objects) - 1; i >= 0; i-- {
		o := p.objects[i]
		if !o.Bounds().Overlaps(near) {
			continue
		}
		if o.Kind == Text || o.Kind == Image || o.Kind == Highlight {
			if o.Box.Overlaps(near) {
				return i
			}
			continue
		}
		for y := near.Min.Y; y < near.Max.Y; y++ {
			for x := near.Min.X; x < near.Max.X; x++ {
				if p.covers(o, x, y) {
					return i
				}
			}
		}
	}
	return -1
}
