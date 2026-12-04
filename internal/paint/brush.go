package paint

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// What a pencil, a brush and an eraser draw is pixels: it is on the
// picture at once and stays where it is. Painting over an object makes
// that object pixels first, as everything is in Paint, so what is painted
// is on it and not under it. Undo brings the object back.

// Tip is what a line is drawn with.
type Tip int

const (
	Pencil Tip = iota // square, and a pixel has the colour or has not
	Brush             // round, with a smooth edge
)

// Stroke is a line while it is being drawn with the mouse. The picture
// gets it when it ends.
type Stroke struct {
	pic   *Picture
	tip   Tip
	ink   color.RGBA
	width int
	last  image.Point
	rect  image.Rectangle // the pixels that the line is on
}

// Stroke starts a line at a point, of a colour and a width.
func (p *Picture) Stroke(tip Tip, ink color.RGBA, width int, at image.Point) *Stroke {
	flat := p.Image()
	p.scratch()
	copy(p.work.Pix, flat.Pix)
	s := &Stroke{pic: p, tip: tip, ink: ink, width: max(1, min(width, MaxWidth)), last: at}
	s.segment(at, at)
	return s
}

// scratch makes the picture that a line is drawn on and the cover of the
// line ready: of the size of the picture, and the cover clear.
func (p *Picture) scratch() {
	if p.work == nil || p.work.Rect != p.base.Rect {
		p.work = image.NewRGBA(p.base.Rect)
		p.cover = make([]uint8, p.base.Rect.Dx()*p.base.Rect.Dy())
		p.covered = image.Rectangle{}
	}
	w := p.base.Rect.Dx()
	for y := p.covered.Min.Y; y < p.covered.Max.Y; y++ {
		clear(p.cover[y*w+p.covered.Min.X : y*w+p.covered.Max.X])
	}
	p.covered = image.Rectangle{}
}

// distance returns how far a pixel is from the part of a line between two
// points.
func distance(x, y int, a, b image.Point) float64 {
	px, py := float64(x-a.X), float64(y-a.Y)
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	if length := dx*dx + dy*dy; length > 0 {
		t := math.Max(0, math.Min(1, (px*dx+py*dy)/length))
		px, py = px-t*dx, py-t*dy
	}
	return math.Hypot(px, py)
}

// segment draws a part of the line and returns the rectangle of the
// pixels that it is on. A pixel that two parts of a line cover is covered
// once, by the most of the two.
func (s *Stroke) segment(a, b image.Point) image.Rectangle {
	p := s.pic
	bounds := p.base.Rect
	w := bounds.Dx()
	reach := s.width/2 + 2
	r := span(a, b).Inset(-reach).Intersect(bounds)
	if s.tip == Brush {
		radius := float64(s.width) / 2
		for y := r.Min.Y; y < r.Max.Y; y++ {
			row := p.cover[y*w:]
			for x := r.Min.X; x < r.Max.X; x++ {
				v := radius + 0.5 - distance(x, y, a, b)
				if v <= 0 {
					continue
				}
				c := uint8(255)
				if v < 1 {
					c = uint8(v*255 + 0.5)
				}
				if c > row[x] {
					row[x] = c
				}
			}
		}
	} else {
		// A square at every pixel of the line from a to b.
		before := s.width / 2
		dx, dy := abs(b.X-a.X), -abs(b.Y-a.Y)
		sx, sy := sign(b.X-a.X), sign(b.Y-a.Y)
		for at, miss := a, dx+dy; ; {
			dot := image.Rect(at.X-before, at.Y-before, at.X-before+s.width, at.Y-before+s.width).Intersect(bounds)
			for y := dot.Min.Y; y < dot.Max.Y; y++ {
				row := p.cover[y*w+dot.Min.X : y*w+dot.Max.X]
				for i := range row {
					row[i] = 255
				}
			}
			if at == b {
				break
			}
			twice := 2 * miss
			if twice >= dy {
				miss += dy
				at.X += sx
			}
			if twice <= dx {
				miss += dx
				at.Y += sy
			}
		}
	}
	ink(p.work, p.Image(), p.cover, r, s.ink)
	s.rect = s.rect.Union(r)
	p.covered = p.covered.Union(r)
	return r
}

// ink writes the pixels of a rectangle of dst: those of src with a colour
// over them, as far as the cover says.
func ink(dst, src *image.RGBA, cover []uint8, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(src.Rect)
	w := src.Rect.Dx()
	rgb := [3]int{int(c.R), int(c.G), int(c.B)}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := src.Pix[src.PixOffset(r.Min.X, y):src.PixOffset(r.Max.X, y)]
		to := dst.Pix[dst.PixOffset(r.Min.X, y):dst.PixOffset(r.Max.X, y)]
		row := cover[y*w+r.Min.X:]
		for x := 0; x < r.Dx(); x++ {
			a := int(row[x])
			for k := 0; k < 3; k++ {
				was := int(from[x*4+k])
				to[x*4+k] = uint8(was + (rgb[k]-was)*a/255)
			}
			to[x*4+3] = 0xFF
		}
	}
}

// To takes the line on to a point. It returns the part of the picture
// that changed.
func (s *Stroke) To(at image.Point) image.Rectangle {
	if at == s.last {
		return image.Rectangle{}
	}
	r := s.segment(s.last, at)
	s.last = at
	return r
}

// Level takes the line on to a point as To does, but no higher and no
// lower than it is.
func (s *Stroke) Level(at image.Point) image.Rectangle {
	at.Y = s.last.Y
	return s.To(at)
}

// Image returns the picture with the line as far as it is.
func (s *Stroke) Image() *image.RGBA { return s.pic.work }

// Bounds returns the part of the picture that the line is on.
func (s *Stroke) Bounds() image.Rectangle { return s.rect }

// End draws the line on the picture. The objects that it goes over become
// pixels with it.
func (s *Stroke) End() bool {
	p := s.pic
	if s.rect.Empty() {
		return false
	}
	p.Begin()
	defer p.End()
	p.sinkUnder(s.rect)
	p.touch(s.rect)
	ink(p.base, p.base, p.cover, s.rect, s.ink)
	return true
}

// sinkUnder sinks the objects that are drawn on a pixel that is covered,
// in a rectangle.
func (p *Picture) sinkUnder(r image.Rectangle) bool {
	w := p.base.Rect.Dx()
	down := make([]bool, len(p.objects))
	for i, o := range p.objects {
		part := o.Bounds().Intersect(r).Intersect(p.base.Rect)
	search:
		for y := part.Min.Y; y < part.Max.Y; y++ {
			for x := part.Min.X; x < part.Max.X; x++ {
				if p.cover[y*w+x] != 0 && p.covers(o, x, y) {
					down[i] = true
					break search
				}
			}
		}
	}
	return p.sink(down)
}

// ---- fill ----

// fillSlack is how far a colour can be from the colour that was clicked
// and still be filled: enough for the noise of a JPEG file, and too
// little to go through a line that is hard to see.
const fillSlack = 8

// under is how many pixels a fill goes on under an object, so the soft
// edge of the object lies on the new colour.
const under = 3

// Fill gives a colour to what is at a point. On an object it is the
// object that gets the colour: its line or its text, or what is inside it
// when that is what the point is on. On the pixels it is the part of the
// picture that has the colour of the point, as far as that goes without a
// break. The objects stay what they are: a fill goes around them and a
// little under them. A pasted picture becomes pixels when it is filled.
func (p *Picture) Fill(at image.Point, c color.RGBA) bool {
	if !at.In(p.base.Rect) {
		return false
	}
	c.A = 0xFF
	p.Begin()
	defer p.End()
	if i := p.ObjectAt(at, 0); i >= 0 {
		o := p.objects[i]
		if o.Kind != Image {
			p.Set(i, p.recolored(o, at, c))
			return true
		}
		p.Merge(i)
	}
	flat := p.Image()
	w, h := flat.Rect.Dx(), flat.Rect.Dy()
	p.scratch()
	start := flat.Pix[flat.PixOffset(at.X, at.Y):][:3:3]
	like := func(x, y int) bool {
		px := flat.Pix[(y*w+x)*4:][:3:3]
		return abs(int(px[0])-int(start[0])) <= fillSlack && abs(int(px[1])-int(start[1])) <= fillSlack &&
			abs(int(px[2])-int(start[2])) <= fillSlack
	}
	// Row by row: the run of pixels that a point is in, and from there the
	// rows above and below it.
	r := image.Rectangle{}
	todo := []image.Point{at}
	for len(todo) > 0 {
		q := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if p.cover[q.Y*w+q.X] != 0 || !like(q.X, q.Y) {
			continue
		}
		left, right := q.X, q.X
		for left > 0 && p.cover[q.Y*w+left-1] == 0 && like(left-1, q.Y) {
			left--
		}
		for right < w-1 && p.cover[q.Y*w+right+1] == 0 && like(right+1, q.Y) {
			right++
		}
		for x := left; x <= right; x++ {
			p.cover[q.Y*w+x] = 255
		}
		r = r.Union(image.Rect(left, q.Y, right+1, q.Y+1))
		for _, y := range []int{q.Y - 1, q.Y + 1} {
			if y < 0 || y >= h {
				continue
			}
			for x := left; x <= right; x++ {
				if p.cover[y*w+x] == 0 && like(x, y) {
					todo = append(todo, image.Pt(x, y))
					for x < right && like(x+1, y) && p.cover[y*w+x+1] == 0 {
						x++ // one point for a run
					}
				}
			}
		}
	}
	// A little under the objects at the edge of the fill.
	for round := 1; round <= under && len(p.objects) > 0; round++ {
		grown := r.Inset(-1).Intersect(flat.Rect)
		mark := uint8(255 - round)
		for y := grown.Min.Y; y < grown.Max.Y; y++ {
			for x := grown.Min.X; x < grown.Max.X; x++ {
				i := y*w + x
				if p.cover[i] != 0 || [3]uint8(flat.Pix[i*4:i*4+3]) == [3]uint8(p.base.Pix[i*4:i*4+3]) {
					continue
				}
				if (x > 0 && p.cover[i-1] > mark) || (x < w-1 && p.cover[i+1] > mark) ||
					(y > 0 && p.cover[i-w] > mark) || (y < h-1 && p.cover[i+w] > mark) {
					p.cover[i] = mark
					r = r.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
	}
	p.covered = r
	p.touch(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if p.cover[y*w+x] != 0 {
				px := p.base.Pix[(y*w+x)*4:][:4:4]
				px[0], px[1], px[2], px[3] = c.R, c.G, c.B, 0xFF
			}
		}
	}
	return true
}

// recolored returns an object in a colour: what is inside it when that is
// what a point is on and the object has an inside, and its line or its
// text otherwise.
func (p *Picture) recolored(o *Object, at image.Point, c color.RGBA) *Object {
	inside := false
	if img := p.sprite(o).img; img != nil && o.Fill.A != 0 && at.In(img.Rect) {
		px := img.Pix[img.PixOffset(at.X, at.Y):][:4:4]
		far := func(to color.RGBA) int {
			return abs(int(px[0])-int(to.R)) + abs(int(px[1])-int(to.G)) + abs(int(px[2])-int(to.B))
		}
		inside = px[3] == 0xFF && far(o.Fill) < far(o.Ink)
	}
	return o.with(func(n *Object) {
		if inside {
			n.Fill = c
		} else {
			n.Ink = c
		}
	})
}

// ---- hiding ----

// Hiding is a way to hide what is in a rectangle. All of them change the
// pixels: what was there is not kept under them, not in the picture and
// not in a file of it.
type Hiding int

const (
	Pixelate Hiding = iota // large squares of one colour each
	Blur                   // out of focus
	BlackOut               // black
)

// Hide makes what is in a rectangle unreadable. The objects that are
// drawn in it become pixels first, so nothing of them is kept either.
func (p *Picture) Hide(r image.Rectangle, how Hiding) bool {
	r = r.Canon().Intersect(p.base.Rect)
	if r.Empty() {
		return false
	}
	p.Begin()
	defer p.End()
	p.sinkIn(r)
	p.touch(r)
	// The size of a square, and how far the blur goes: a third of the
	// rectangle, so a line of text in it is three squares high at most.
	size := max(8, min(32, min(r.Dx(), r.Dy())/3))
	switch how {
	case Pixelate:
		pixelate(p.base, r, size)
	case Blur:
		for range 3 {
			blur(p.base, r, size)
		}
	default:
		fill(p.base, r, color.RGBA{0, 0, 0, 0xFF})
	}
	return true
}

// pixelate gives every square of a size in a rectangle one colour: that
// of all its pixels together, and a little off, so the colour does not
// tell which letters made it.
func pixelate(img *image.RGBA, r image.Rectangle, size int) {
	for top := r.Min.Y; top < r.Max.Y; top += size {
		for left := r.Min.X; left < r.Max.X; left += size {
			square := image.Rect(left, top, left+size, top+size).Intersect(r)
			var sum [3]int
			for y := square.Min.Y; y < square.Max.Y; y++ {
				row := img.Pix[img.PixOffset(square.Min.X, y):img.PixOffset(square.Max.X, y)]
				for i := 0; i+3 < len(row); i += 4 {
					sum[0], sum[1], sum[2] = sum[0]+int(row[i]), sum[1]+int(row[i+1]), sum[2]+int(row[i+2])
				}
			}
			n := square.Dx() * square.Dy()
			off := rand.IntN(17) - 8
			var c color.RGBA
			c.R = uint8(max(0, min(255, sum[0]/n+off)))
			c.G = uint8(max(0, min(255, sum[1]/n+off)))
			c.B = uint8(max(0, min(255, sum[2]/n+off)))
			fill(img, square, c)
		}
	}
}

// blur gives every pixel of a rectangle the colour of the pixels around
// it together, as far as reach, first across and then down. Nothing from
// outside the rectangle gets in.
func blur(img *image.RGBA, r image.Rectangle, reach int) {
	line := make([]uint8, max(r.Dx(), r.Dy())*3)
	// run blurs n pixels that are step bytes apart.
	run := func(pix []uint8, n, step int) {
		for i := 0; i < n; i++ {
			copy(line[i*3:i*3+3], pix[i*step:])
		}
		for k := 0; k < 3; k++ {
			sum, count := 0, 0
			for i := 0; i <= min(reach, n-1); i++ {
				sum, count = sum+int(line[i*3+k]), count+1
			}
			for i := 0; i < n; i++ {
				pix[i*step+k] = uint8(sum / count)
				if in := i + reach + 1; in < n {
					sum, count = sum+int(line[in*3+k]), count+1
				}
				if out := i - reach; out >= 0 {
					sum, count = sum-int(line[out*3+k]), count-1
				}
			}
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		run(img.Pix[img.PixOffset(r.Min.X, y):], r.Dx(), 4)
	}
	for x := r.Min.X; x < r.Max.X; x++ {
		run(img.Pix[img.PixOffset(x, r.Min.Y):], r.Dy(), img.Stride)
	}
}

// ColorAt returns the colour that the picture shows at a point.
func (p *Picture) ColorAt(at image.Point) (color.RGBA, bool) {
	if !at.In(p.base.Rect) {
		return color.RGBA{}, false
	}
	flat := p.Image()
	px := flat.Pix[flat.PixOffset(at.X, at.Y):][:3:3]
	return color.RGBA{px[0], px[1], px[2], 0xFF}, true
}
