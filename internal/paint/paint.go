// Package paint is the picture that paint4win works on: the pixels, as in
// Paint, and the objects that lie on them and can still be changed: lines,
// arrows, rectangles, ellipses, highlights, texts, callouts, steps and
// pasted pictures. What a pencil or a brush draws is pixels at once.
//
// A PNG file of a picture is the picture as it shows, so every program
// opens it. The objects, and the pixels that are under them, are in a
// chunk of that file that other programs skip, see file.go. The package
// has no user interface and is tested on any platform.
package paint

import (
	"image"
	"image/color"
	"image/draw"
	"slices"

	xdraw "golang.org/x/image/draw"
)

// MaxPixels is how many pixels a picture can have.
const MaxPixels = 1 << 26

// undoBytes is how many bytes of pixels are kept to undo with. The steps
// that need more are forgotten, the oldest first.
const undoBytes = 512 << 20

// Picture is the pixels and the objects that lie on them.
type Picture struct {
	// Type draws the text of the objects. Without it they have none.
	Type Typesetter

	base    *image.RGBA // the pixels, without gaps
	objects []*Object   // what lies on them, the lowest first
	sprites map[*Object]*sprite

	flat    *image.RGBA     // the pixels with the objects on them, nil until asked for
	stale   image.Rectangle // the part of flat that is no longer right
	changed image.Rectangle // the part that changed since Changed was asked

	open       *step // the step that is being taken
	depth      int   // how many times it was begun and not ended
	undo, redo []*step

	// For a line that is being drawn: the picture with the line, how much
	// of every pixel the line covers, and where that is not nothing.
	work    *image.RGBA
	cover   []uint8
	covered image.Rectangle
}

// step is what Undo takes back at once: the objects as they were, and the
// pixels as they were, either all of them or those of a rectangle.
type step struct {
	objects []*Object
	whole   *image.RGBA
	rect    image.Rectangle
	pix     []uint8
}

func (s *step) bytes() int {
	n := len(s.pix)
	if s.whole != nil {
		n += len(s.whole.Pix)
	}
	return n
}

// New makes a picture of pixels. Where they have gaps it is white.
func New(img image.Image, t Typesetter) *Picture {
	b := img.Bounds()
	base := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(base, base.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(base, base.Rect, img, b.Min, draw.Over)
	return &Picture{Type: t, base: base, sprites: map[*Object]*sprite{}, changed: base.Rect}
}

// Blank makes a picture of a size in one colour.
func Blank(w, h int, c color.RGBA, t Typesetter) *Picture {
	base := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	fill(base, base.Rect, c)
	return &Picture{Type: t, base: base, sprites: map[*Object]*sprite{}, changed: base.Rect}
}

// fill gives the pixels of a rectangle a colour.
func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]
		for i := 0; i+3 < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, 0xFF
		}
	}
}

// Pixels returns a part of an image as pixels of their own, from 0, 0.
func Pixels(img *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(img.Rect)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return out
}

// Bounds returns the size of the picture, from 0, 0.
func (p *Picture) Bounds() image.Rectangle { return p.base.Rect }

// Objects returns what lies on the picture, the lowest first. It is not
// to be changed by who asks.
func (p *Picture) Objects() []*Object { return p.objects }

// Object returns the object with a number, or nil when there is none.
func (p *Picture) Object(i int) *Object {
	if i < 0 || i >= len(p.objects) {
		return nil
	}
	return p.objects[i]
}

// Index returns the number of an object, or -1 when it is not on the
// picture.
func (p *Picture) Index(o *Object) int { return slices.Index(p.objects, o) }

// Image returns the picture as it shows, is saved and is copied: the
// pixels with the objects on them. It is not to be changed by who asks.
func (p *Picture) Image() *image.RGBA {
	if p.flat == nil || p.flat.Rect != p.base.Rect {
		p.flat = image.NewRGBA(p.base.Rect)
		p.stale = p.base.Rect
	}
	if !p.stale.Empty() {
		p.compose(p.flat, p.stale)
		p.stale = image.Rectangle{}
	}
	return p.flat
}

// Changed returns the part of the picture that changed since it was asked
// the last time.
func (p *Picture) Changed() image.Rectangle {
	r := p.changed
	p.changed = image.Rectangle{}
	return r
}

// mark tells that a part of the picture shows something else.
func (p *Picture) mark(r image.Rectangle) {
	r = r.Intersect(p.base.Rect)
	p.stale = p.stale.Union(r)
	p.changed = p.changed.Union(r)
}

// ---- steps ----

// Begin opens a step: all that changes until End is taken back by Undo at
// once. A step that is begun in a step is a part of it.
func (p *Picture) Begin() {
	if p.depth == 0 {
		p.open = &step{objects: p.objects}
	}
	p.depth++
}

// End closes a step. It reports whether the picture changed in it, when it
// is not a part of another step.
func (p *Picture) End() bool {
	if p.depth == 0 {
		return false
	}
	if p.depth--; p.depth > 0 {
		return false
	}
	s := p.open
	p.open = nil
	// What was made larger or smaller in a hurry is done well now.
	for _, o := range p.objects {
		if sp, ok := p.sprites[o]; ok && sp.rough {
			delete(p.sprites, o)
			p.mark(o.Bounds())
		}
	}
	if s.whole == nil && s.rect.Empty() && slices.Equal(s.objects, p.objects) {
		return false
	}
	p.undo, p.redo = append(p.undo, s), nil
	p.prune()
	// Forget the oldest steps when they take too much room.
	total := 0
	for i := len(p.undo) - 1; i >= 0; i-- {
		if total += p.undo[i].bytes(); total > undoBytes && i < len(p.undo)-1 {
			p.undo = slices.Clone(p.undo[i+1:])
			break
		}
	}
	return true
}

// Cancel gives up the step that is open: the picture is as it was when
// the step began.
func (p *Picture) Cancel() {
	if p.depth == 0 {
		return
	}
	s := p.open
	p.open, p.depth = nil, 0
	p.swap(s)
	p.prune()
}

// Stepping tells that a step is open.
func (p *Picture) Stepping() bool { return p.depth > 0 }

// swap gives the picture the objects and the pixels of a step, and the
// step those of the picture.
func (p *Picture) swap(s *step) {
	p.objects, s.objects = s.objects, p.objects
	switch {
	case s.whole != nil:
		p.base, s.whole = s.whole, p.base
		p.fresh()
	case !s.rect.Empty():
		w := s.rect.Dx() * 4
		row := make([]uint8, w)
		for y := 0; y < s.rect.Dy(); y++ {
			here := p.base.Pix[p.base.PixOffset(s.rect.Min.X, s.rect.Min.Y+y):][:w]
			there := s.pix[y*w:][:w]
			copy(row, here)
			copy(here, there)
			copy(there, row)
		}
	}
	p.stale, p.changed = p.base.Rect, p.base.Rect
}

// fresh forgets what was kept for pixels of another size.
func (p *Picture) fresh() {
	p.flat, p.work, p.cover, p.covered = nil, nil, nil, image.Rectangle{}
	p.sprites = map[*Object]*sprite{}
	p.stale, p.changed = p.base.Rect, p.base.Rect
}

// prune forgets the drawings of objects that are no longer on the picture.
func (p *Picture) prune() {
	if len(p.sprites) <= len(p.objects) {
		return
	}
	keep := make(map[*Object]*sprite, len(p.objects))
	for _, o := range p.objects {
		if sp, ok := p.sprites[o]; ok {
			keep[o] = sp
		}
	}
	p.sprites = keep
}

func (p *Picture) CanUndo() bool { return len(p.undo) > 0 && p.depth == 0 }
func (p *Picture) CanRedo() bool { return len(p.redo) > 0 && p.depth == 0 }

// Undo takes back the last step.
func (p *Picture) Undo() bool {
	if !p.CanUndo() {
		return false
	}
	s := p.undo[len(p.undo)-1]
	p.undo = p.undo[:len(p.undo)-1]
	p.swap(s)
	p.redo = append(p.redo, s)
	p.prune()
	return true
}

// Redo takes the step again that Undo took back.
func (p *Picture) Redo() bool {
	if !p.CanRedo() {
		return false
	}
	s := p.redo[len(p.redo)-1]
	p.redo = p.redo[:len(p.redo)-1]
	p.swap(s)
	p.undo = append(p.undo, s)
	p.prune()
	return true
}

// touch tells that the pixels of a rectangle are about to change, so the
// step that is open keeps what they were.
func (p *Picture) touch(r image.Rectangle) {
	r = r.Intersect(p.base.Rect)
	if r.Empty() {
		return
	}
	p.mark(r)
	s := p.open
	if s == nil || s.whole != nil || r.In(s.rect) {
		return
	}
	all := s.rect.Union(r)
	w := all.Dx() * 4
	pix := make([]uint8, w*all.Dy())
	for y := 0; y < all.Dy(); y++ { // as they are, which is as they were outside the rectangle of before
		copy(pix[y*w:][:w], p.base.Pix[p.base.PixOffset(all.Min.X, all.Min.Y+y):])
	}
	if !s.rect.Empty() { // and as they were inside it
		was := s.rect.Dx() * 4
		for y := 0; y < s.rect.Dy(); y++ {
			copy(pix[(s.rect.Min.Y-all.Min.Y+y)*w+(s.rect.Min.X-all.Min.X)*4:][:was], s.pix[y*was:])
		}
	}
	s.rect, s.pix = all, pix
}

// setBase gives the picture other pixels, of any size.
func (p *Picture) setBase(img *image.RGBA) {
	if s := p.open; s != nil && s.whole == nil {
		// The pixels of before are kept as they were when the step began.
		if !s.rect.Empty() {
			w := s.rect.Dx() * 4
			for y := 0; y < s.rect.Dy(); y++ {
				copy(p.base.Pix[p.base.PixOffset(s.rect.Min.X, s.rect.Min.Y+y):][:w], s.pix[y*w:])
			}
			s.rect, s.pix = image.Rectangle{}, nil
		}
		s.whole = p.base
	}
	p.base = img
	p.fresh()
}

// ---- objects ----

// lastStep returns the highest number that a step has.
func (p *Picture) lastStep() int {
	last := 0
	for _, o := range p.objects {
		if o.Kind == Step {
			last = max(last, o.Step)
		}
	}
	return last
}

// Add lays an object on the picture, on top, and returns its number. A
// step without a number gets the next one.
func (p *Picture) Add(o *Object) int {
	p.Begin()
	defer p.End()
	o = p.fit(o)
	if o.Kind == Step && o.Step < 1 {
		next := p.lastStep() + 1
		o = o.with(func(n *Object) { n.Step = next })
	}
	p.objects = append(slices.Clone(p.objects), o)
	p.mark(o.Bounds())
	return len(p.objects) - 1
}

// Set puts another object in the place of one: the same one at another
// place, in another colour or with another text.
func (p *Picture) Set(i int, o *Object) {
	old := p.Object(i)
	if old == nil {
		return
	}
	p.Begin()
	defer p.End()
	if o = p.fit(o); o == old {
		return
	}
	p.carry(old, o)
	delete(p.sprites, old)
	p.objects = slices.Clone(p.objects)
	p.objects[i] = o
	p.mark(old.Bounds())
	p.mark(o.Bounds())
}

// Delete takes an object off the picture. The steps after a step that is
// taken off get its number and those after it.
func (p *Picture) Delete(i int) {
	old := p.Object(i)
	if old == nil {
		return
	}
	p.Begin()
	defer p.End()
	p.objects = slices.Delete(slices.Clone(p.objects), i, i+1)
	p.mark(old.Bounds())
	if old.Kind == Step {
		p.renumber(func(n int) int {
			if n > old.Step {
				return n - 1
			}
			return n
		})
	}
}

// renumber gives the steps other numbers.
func (p *Picture) renumber(number func(int) int) {
	for i, o := range p.objects {
		if o.Kind != Step {
			continue
		}
		if n := number(o.Step); n != o.Step {
			p.objects[i] = o.with(func(c *Object) { c.Step = n })
			delete(p.sprites, o)
			p.mark(o.Bounds())
		}
	}
}

// SetStep gives a step another number. The steps between its old number
// and its new one move up or down by one, so every number is there once.
func (p *Picture) SetStep(i, number int) {
	o := p.Object(i)
	if o == nil || o.Kind != Step {
		return
	}
	was, will := o.Step, max(1, min(number, p.lastStep()))
	if was == will {
		return
	}
	p.Begin()
	defer p.End()
	p.objects = slices.Clone(p.objects)
	p.renumber(func(n int) int {
		switch {
		case n == was:
			return will
		case was < n && n <= will:
			return n - 1
		case will <= n && n < was:
			return n + 1
		}
		return n
	})
}

// Raise lays an object on top of the others and returns its new number.
func (p *Picture) Raise(i int) int {
	o := p.Object(i)
	if o == nil || i == len(p.objects)-1 {
		return i
	}
	p.Begin()
	defer p.End()
	p.objects = append(slices.Delete(slices.Clone(p.objects), i, i+1), o)
	p.mark(o.Bounds())
	return len(p.objects) - 1
}

// Lower lays an object under the others and returns its new number.
func (p *Picture) Lower(i int) int {
	o := p.Object(i)
	if o == nil || i == 0 {
		return i
	}
	p.Begin()
	defer p.End()
	p.objects = slices.Insert(slices.Delete(slices.Clone(p.objects), i, i+1), 0, o)
	p.mark(o.Bounds())
	return 0
}

// sink makes objects a part of the pixels: they are drawn on them and are
// objects no longer. An object that lies under one that sinks, where that
// one is drawn, sinks with it, or it would come to lie on top of it. It
// reports whether any object sank.
func (p *Picture) sink(down []bool) bool {
	any := false
	for i := len(p.objects) - 1; i >= 0; i-- {
		if !down[i] {
			continue
		}
		any = true
		for j := i - 1; j >= 0; j-- {
			if !down[j] && p.overlap(p.objects[j], p.objects[i]) {
				down[j] = true
			}
		}
	}
	if !any {
		return false
	}
	p.Begin()
	defer p.End()
	var stay []*Object
	for i, o := range p.objects {
		if !down[i] {
			stay = append(stay, o)
			continue
		}
		if sp := p.sprite(o); sp.rough {
			delete(p.sprites, o)
			depth := p.depth
			p.depth = 0 // not in a hurry
			p.sprite(o)
			p.depth = depth
		}
		r := o.Bounds().Intersect(p.base.Rect)
		p.touch(r)
		p.lay(p.base, o, r)
	}
	p.objects = stay
	return true
}

// sinkIn sinks the objects that are drawn on a pixel of a rectangle.
func (p *Picture) sinkIn(r image.Rectangle) bool {
	down := make([]bool, len(p.objects))
	for i, o := range p.objects {
		part := o.Bounds().Intersect(r).Intersect(p.base.Rect)
	search:
		for y := part.Min.Y; y < part.Max.Y; y++ {
			for x := part.Min.X; x < part.Max.X; x++ {
				if p.covers(o, x, y) {
					down[i] = true
					break search
				}
			}
		}
	}
	return p.sink(down)
}

// Merge makes an object a part of the pixels, as if it was painted. See
// sink for the objects that go with it.
func (p *Picture) Merge(i int) bool {
	if p.Object(i) == nil {
		return false
	}
	down := make([]bool, len(p.objects))
	down[i] = true
	return p.sink(down)
}

// MergeAll makes all objects a part of the pixels.
func (p *Picture) MergeAll() bool {
	down := make([]bool, len(p.objects))
	for i := range down {
		down[i] = true
	}
	return p.sink(down)
}

// ---- parts of the picture ----

// Lift cuts a rectangle out of the picture and makes an object of it,
// which can be moved. What it leaves behind gets a colour. The objects
// that are drawn in the rectangle become pixels first. With keep nothing
// is cut out: the object is a copy of what the rectangle shows. It returns
// the number of the object, or -1 when the rectangle is not on the
// picture.
func (p *Picture) Lift(r image.Rectangle, behind color.RGBA, keep bool) int {
	r = r.Canon().Intersect(p.base.Rect)
	if r.Empty() {
		return -1
	}
	p.Begin()
	defer p.End()
	var pix *image.RGBA
	if keep {
		pix = Pixels(p.Image(), r)
	} else {
		p.sinkIn(r)
		pix = Pixels(p.base, r)
		p.touch(r)
		fill(p.base, r, behind)
	}
	return p.Add(&Object{Kind: Image, Box: r, Pix: pix})
}

// Erase gives a rectangle of the picture a colour. The objects that are
// drawn in it become pixels first.
func (p *Picture) Erase(r image.Rectangle, c color.RGBA) bool {
	r = r.Canon().Intersect(p.base.Rect)
	if r.Empty() {
		return false
	}
	p.Begin()
	defer p.End()
	p.sinkIn(r)
	p.touch(r)
	fill(p.base, r, c)
	return true
}

// keepOn takes the objects that are not on the picture off it, and cuts
// off of a pasted picture what is not on it: nothing stays that the
// picture does not show.
func (p *Picture) keepOn() {
	var stay []*Object
	for _, o := range p.objects {
		if !o.Bounds().Overlaps(p.base.Rect) {
			continue
		}
		stay = append(stay, p.clipped(o))
	}
	p.objects = stay
}

// clipped returns a pasted picture without what is off the picture.
func (p *Picture) clipped(o *Object) *Object {
	if o.Kind != Image || o.Pix == nil || o.Box.In(p.base.Rect) {
		return o
	}
	on := o.Box.Intersect(p.base.Rect)
	shown := image.NewRGBA(on)
	if o.Box.Size() == o.Pix.Rect.Size() {
		draw.Draw(shown, on, o.Pix, o.Pix.Rect.Min.Add(on.Min.Sub(o.Box.Min)), draw.Src)
	} else {
		xdraw.CatmullRom.Scale(shown, o.Box, o.Pix, o.Pix.Rect, xdraw.Src, nil)
	}
	return o.with(func(n *Object) { n.Box, n.Pix = on, Pixels(shown, on) })
}

// Crop makes a part of the picture the picture. The objects stay where
// they are on it, and those that are not on the part are gone. It reports
// whether there was anything to cut off.
func (p *Picture) Crop(r image.Rectangle) bool {
	r = r.Canon().Intersect(p.base.Rect)
	if r.Empty() || r == p.base.Rect {
		return false
	}
	p.Begin()
	defer p.End()
	objects := make([]*Object, len(p.objects))
	for i, o := range p.objects {
		objects[i] = o.Moved(image.Point{}.Sub(r.Min))
	}
	p.setBase(Pixels(p.base, r))
	p.objects = objects
	p.keepOn()
	return true
}

// Resize gives the picture another size. Its left top stays where it is:
// what is new at the right and at the bottom gets a colour, and what no
// longer fits is cut off.
func (p *Picture) Resize(w, h int, c color.RGBA) bool {
	w, h = max(w, 1), max(h, 1)
	if (w == p.base.Rect.Dx() && h == p.base.Rect.Dy()) || w*h > MaxPixels {
		return false
	}
	p.Begin()
	defer p.End()
	base := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(base, base.Rect, c)
	draw.Draw(base, base.Rect, p.base, image.Point{}, draw.Src)
	objects := p.objects
	p.setBase(base)
	p.objects = objects
	p.keepOn()
	return true
}

// Scale makes the picture, with all that is on it, larger or smaller.
func (p *Picture) Scale(w, h int) bool {
	w, h = max(w, 1), max(h, 1)
	was := p.base.Rect.Size()
	if (w == was.X && h == was.Y) || w*h > MaxPixels {
		return false
	}
	p.Begin()
	defer p.End()
	base := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(base, base.Rect, p.base, p.base.Rect, xdraw.Src, nil)
	for i := 3; i < len(base.Pix); i += 4 {
		base.Pix[i] = 0xFF
	}
	fx, fy := float64(w)/float64(was.X), float64(h)/float64(was.Y)
	objects := make([]*Object, len(p.objects))
	for i, o := range p.objects {
		objects[i] = o.scaled(fx, fy)
	}
	p.setBase(base)
	for i, o := range objects {
		objects[i] = p.fit(o)
	}
	p.objects = objects
	return true
}

// sinkLetters makes the texts and the callouts a part of the pixels: they
// cannot be turned or mirrored as objects.
func (p *Picture) sinkLetters() {
	down := make([]bool, len(p.objects))
	for i, o := range p.objects {
		down[i] = o.Lettered()
	}
	p.sink(down)
}

// Turn turns the picture, with all that is on it, a number of quarters to
// the right. A text and a callout become pixels first.
func (p *Picture) Turn(quarters int) bool {
	quarters = (quarters%4 + 4) % 4
	if quarters == 0 {
		return false
	}
	p.Begin()
	defer p.End()
	p.sinkLetters()
	for ; quarters > 0; quarters-- {
		size := p.base.Rect.Size()
		objects := make([]*Object, len(p.objects))
		for i, o := range p.objects {
			objects[i] = o.turned(size)
		}
		p.setBase(turn(p.base))
		p.objects = objects
	}
	return true
}

// Flip mirrors the picture, with all that is on it: left to right, or top
// to bottom with down. A text and a callout become pixels first.
func (p *Picture) Flip(down bool) bool {
	p.Begin()
	defer p.End()
	p.sinkLetters()
	size := p.base.Rect.Size()
	objects := make([]*Object, len(p.objects))
	for i, o := range p.objects {
		objects[i] = o.flipped(size)
	}
	p.setBase(flip(p.base))
	p.objects = objects
	if down { // mirrored and turned upside down
		p.Turn(2)
	}
	return true
}
