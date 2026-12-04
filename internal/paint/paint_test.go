package paint

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

var (
	white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	black = color.RGBA{0x00, 0x00, 0x00, 0xFF}
	red   = color.RGBA{0xFF, 0x00, 0x00, 0xFF}
	green = color.RGBA{0x00, 0x80, 0x00, 0xFF}
	blue  = color.RGBA{0x00, 0x00, 0xFF, 0xFF}
)

// blocks draws every letter as a block, half as wide as it is high.
type blocks struct{}

func (blocks) Size(f Font, text string) image.Point {
	lines := strings.Split(text, "\n")
	widest := 0
	for _, line := range lines {
		widest = max(widest, len([]rune(line)))
	}
	return image.Pt(widest*f.Size/2, len(lines)*f.Size)
}

func (b blocks) Draw(f Font, text string) *image.Alpha {
	size := b.Size(f, text)
	mask := image.NewAlpha(image.Rect(0, 0, size.X, size.Y))
	for y, line := range strings.Split(text, "\n") {
		for x, r := range []rune(line) {
			if r == ' ' {
				continue
			}
			for py := y*f.Size + 1; py < (y+1)*f.Size-1; py++ {
				for px := x*f.Size/2 + 1; px < (x+1)*f.Size/2-1; px++ {
					mask.SetAlpha(px, py, color.Alpha{0xFF})
				}
			}
		}
	}
	return mask
}

func blank(w, h int) *Picture { return Blank(w, h, white, blocks{}) }

// place is the box of a text before it is fitted to the text: its left
// top.
func place(x, y int) image.Rectangle {
	return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y)}
}

func at(p *Picture, x, y int) color.RGBA {
	c, _ := p.ColorAt(image.Pt(x, y))
	return c
}

func want(t *testing.T, p *Picture, x, y int, c color.RGBA, what string) {
	t.Helper()
	if got := at(p, x, y); got != c {
		t.Errorf("%s: %d,%d is %v, want %v", what, x, y, got, c)
	}
}

func same(a, b *image.RGBA) bool {
	return a.Rect == b.Rect && bytes.Equal(a.Pix, b.Pix)
}

func TestShapes(t *testing.T) {
	p := blank(100, 80)
	p.Add(&Object{Kind: Rect, Box: image.Rect(10, 10, 50, 40), Ink: red, Fill: blue, Width: 3})
	want(t, p, 10, 10, red, "the corner of the line")
	want(t, p, 12, 25, red, "the line")
	want(t, p, 13, 25, blue, "the inside")
	want(t, p, 49, 39, red, "the far corner")
	want(t, p, 50, 40, white, "past the far corner")
	want(t, p, 9, 25, white, "outside")

	p.Add(&Object{Kind: Rect, Box: image.Rect(60, 10, 90, 40), Ink: black, Width: 1})
	want(t, p, 60, 20, black, "a thin line")
	want(t, p, 61, 20, white, "inside a rectangle without a fill")

	p.Add(&Object{Kind: Line, From: image.Pt(5, 60), To: image.Pt(40, 60), Ink: green, Width: 1})
	want(t, p, 5, 60, green, "the start of a level line")
	want(t, p, 40, 60, green, "the end of a level line")
	want(t, p, 20, 59, white, "above a level line")
	want(t, p, 20, 61, white, "below a level line")

	p.Add(&Object{Kind: Ellipse, Box: image.Rect(60, 50, 90, 76), Ink: black, Fill: red, Width: 2})
	want(t, p, 75, 63, red, "inside an ellipse")
	want(t, p, 75, 51, black, "the top of an ellipse")
	want(t, p, 61, 51, white, "the corner of the box of an ellipse")

	p.Add(&Object{Kind: Arrow, From: image.Pt(10, 70), To: image.Pt(50, 70), Ink: blue, Width: 3})
	want(t, p, 12, 70, blue, "the line of an arrow")
	want(t, p, 48, 70, blue, "the head of an arrow")
	want(t, p, 30, 64, white, "behind the head")
	if got := at(p, 36, 66); got == white {
		t.Errorf("the head of the arrow is no wider than its line")
	}

	p.Add(&Object{Kind: Highlight, Box: image.Rect(0, 0, 20, 20), Ink: color.RGBA{0xFF, 0xFF, 0x00, 0xFF}})
	want(t, p, 2, 2, color.RGBA{0xFF, 0xFF, 0x00, 0xFF}, "a highlight on white")
	want(t, p, 11, 11, red, "a highlight on red") // no blue in it to take away
	if len(p.Objects()) != 6 {
		t.Errorf("there are %d objects", len(p.Objects()))
	}
}

func TestTextAndCallout(t *testing.T) {
	p := blank(200, 120)
	i := p.Add(&Object{Kind: Text, Box: place(10, 10), Ink: black, Font: Font{Name: "Test", Size: 16}, Text: "ab\ncde"})
	o := p.Object(i)
	if o.Box.Dx() != 3*8+2*4 || o.Box.Dy() != 2*16+2*2 {
		t.Errorf("the box of the text is %v", o.Box)
	}
	want(t, p, 10+4+3, 10+2+5, black, "a letter")
	want(t, p, 10+4+8*2+3, 10+2+5, white, "after the first line")
	if got := p.ObjectAt(image.Pt(10+4+8*2+3, 10+2+5), 0); got != i {
		t.Errorf("a text is taken hold of anywhere in its box, got %d", got)
	}
	p.Set(i, o.with(func(n *Object) { n.Text, n.Fill = "x", blue }))
	if o = p.Object(i); o.Box.Dx() != 8+2*4 {
		t.Errorf("the box of the shorter text is %v", o.Box)
	}
	want(t, p, 11, 11, blue, "behind the text")
	// While it is typed the letters are left to who types them.
	p.Set(i, o.with(func(n *Object) { n.Typing = true }))
	want(t, p, 10+4+3, 10+2+5, blue, "a letter that is being typed")

	c := p.Add(&Object{Kind: Callout, Box: place(60, 20), To: image.Pt(150, 110), Ink: black, Fill: white, Width: 2,
		Font: Font{Size: 12}, Text: "look"})
	co := p.Object(c)
	if !co.Bounds().Overlaps(image.Rect(150, 110, 151, 111)) {
		t.Errorf("the callout does not reach what it points at: %v", co.Bounds())
	}
	if got := p.ObjectAt(image.Pt(149, 109), 2); got != c {
		t.Errorf("the tail of the callout is not found, got %d", got)
	}
	if h := co.Handles(); len(h) != 1 || h[0] != co.To {
		t.Errorf("the handles of a callout are %v", h)
	}
}

func TestUndo(t *testing.T) {
	p := blank(60, 60)
	first := Pixels(p.Image(), p.Bounds())
	if p.CanUndo() || p.Undo() {
		t.Fatal("nothing to undo yet")
	}
	i := p.Add(&Object{Kind: Rect, Box: image.Rect(10, 10, 30, 30), Ink: red, Fill: red, Width: 1})
	with := Pixels(p.Image(), p.Bounds())
	p.Set(i, p.Object(i).Moved(image.Pt(20, 20)))
	want(t, p, 15, 15, white, "where it was")
	want(t, p, 35, 35, red, "where it is")
	if !p.Undo() || !same(p.Image(), with) {
		t.Fatal("undo of a move")
	}
	if !p.Undo() || !same(p.Image(), first) || len(p.Objects()) != 0 {
		t.Fatal("undo of an object")
	}
	if !p.Redo() || !same(p.Image(), with) || !p.Redo() {
		t.Fatal("redo")
	}
	want(t, p, 35, 35, red, "after redo")
	if p.CanRedo() {
		t.Fatal("nothing to redo")
	}

	// A step of many changes is one, and nothing of it stays when it is
	// given up.
	before := Pixels(p.Image(), p.Bounds())
	p.Begin()
	for d := 1; d <= 5; d++ {
		p.Set(i, p.Object(i).Moved(image.Pt(1, 1)))
	}
	p.Erase(image.Rect(0, 0, 5, 5), blue)
	if !p.End() {
		t.Fatal("the step changed nothing")
	}
	want(t, p, 2, 2, blue, "erased")
	if !p.Undo() || !same(p.Image(), before) {
		t.Fatal("undo of a step of many changes")
	}
	p.Begin()
	p.Set(i, p.Object(i).Moved(image.Pt(-9, -9)))
	p.Erase(image.Rect(40, 0, 50, 10), blue)
	p.Resize(80, 80, green)
	p.Cancel()
	if !same(p.Image(), before) || p.Stepping() {
		t.Fatal("a step that is given up")
	}
	p.Begin()
	if p.End() {
		t.Fatal("a step in which nothing changed")
	}
}

func TestStrokes(t *testing.T) {
	p := blank(100, 100)
	box := p.Add(&Object{Kind: Rect, Box: image.Rect(40, 40, 80, 80), Ink: blue, Fill: blue, Width: 1})
	far := p.Add(&Object{Kind: Rect, Box: image.Rect(5, 80, 15, 90), Ink: green, Fill: green, Width: 1})
	_ = box

	// A pencil of one pixel next to the objects: they stay objects.
	s := p.Stroke(Pencil, black, 1, image.Pt(5, 5))
	s.To(image.Pt(30, 5))
	want(t, p, 20, 5, white, "before the line ends")
	if c := s.Image().RGBAAt(20, 5); c != black {
		t.Errorf("the line as far as it is: %v", c)
	}
	if !s.End() {
		t.Fatal("the line was not drawn")
	}
	want(t, p, 5, 5, black, "the start of the pencil")
	want(t, p, 30, 5, black, "the end of the pencil")
	want(t, p, 20, 4, white, "above the pencil")
	want(t, p, 20, 6, white, "below the pencil")
	if len(p.Objects()) != 2 {
		t.Fatalf("a line next to the objects left %d of them", len(p.Objects()))
	}

	// A brush over the box: it is on the box, and the box is pixels.
	s = p.Stroke(Brush, red, 6, image.Pt(30, 60))
	s.To(image.Pt(90, 60))
	s.End()
	want(t, p, 60, 60, red, "the brush on the box")
	want(t, p, 60, 50, blue, "the box under the brush")
	if len(p.Objects()) != 1 || p.Objects()[0].Ink != green {
		t.Fatalf("after painting over the box: %d objects", len(p.Objects()))
	}
	_ = far
	if !p.Undo() || len(p.Objects()) != 2 {
		t.Fatal("undo brings the box back")
	}
	want(t, p, 60, 60, blue, "the box without the brush")
	p.Set(0, p.Object(0).Moved(image.Pt(-30, -30)))
	want(t, p, 70, 70, white, "the box is an object again, and what was under it is as it was")

	// A soft edge: a pixel that is half covered is half the colour.
	p = blank(40, 40)
	s = p.Stroke(Brush, black, 8, image.Pt(20, 20))
	s.End()
	want(t, p, 20, 20, black, "the middle of a dot")
	if c := at(p, 20, 16); c == black || c == white {
		t.Errorf("the edge of a dot is %v", c)
	}
	// An eraser is a square pencil in the colour behind.
	s = p.Stroke(Pencil, white, 8, image.Pt(20, 20))
	s.End()
	want(t, p, 16, 16, white, "erased")
	want(t, p, 23, 23, white, "erased")
}

// An object under one that is painted over becomes pixels with it, or it
// would come to lie on top of it.
func TestSinkTakesWhatIsUnder(t *testing.T) {
	p := blank(100, 60)
	p.Add(&Object{Kind: Rect, Box: image.Rect(10, 10, 50, 50), Ink: blue, Fill: blue, Width: 1})  // under
	p.Add(&Object{Kind: Rect, Box: image.Rect(30, 20, 70, 40), Ink: red, Fill: red, Width: 1})    // on it
	p.Add(&Object{Kind: Rect, Box: image.Rect(60, 5, 90, 30), Ink: green, Fill: green, Width: 1}) // on that
	p.Add(&Object{Kind: Rect, Box: image.Rect(80, 40, 95, 55), Ink: black, Fill: black, Width: 1})
	shown := Pixels(p.Image(), p.Bounds())
	if !p.Merge(1) {
		t.Fatal("nothing merged")
	}
	if !same(p.Image(), shown) {
		t.Error("merging changed what the picture shows")
	}
	if got := p.Objects(); len(got) != 2 || got[0].Ink != green || got[1].Ink != black {
		t.Fatalf("after merging the red one: %d objects", len(got))
	}
	want(t, p, 65, 25, green, "the green one stays on top")
	if !p.MergeAll() || len(p.Objects()) != 0 || !same(p.Image(), shown) {
		t.Error("merging all")
	}
	if p.MergeAll() {
		t.Error("nothing left to merge")
	}
}

func TestFill(t *testing.T) {
	p := blank(100, 100)
	// On the pixels: as far as the colour goes.
	s := p.Stroke(Pencil, black, 1, image.Pt(50, 0))
	s.To(image.Pt(50, 99))
	s.End()
	if !p.Fill(image.Pt(10, 10), red) {
		t.Fatal("nothing filled")
	}
	want(t, p, 49, 99, red, "left of the line")
	want(t, p, 50, 50, black, "the line")
	want(t, p, 51, 50, white, "right of the line")
	p.Undo()
	want(t, p, 10, 10, white, "undo of a fill")

	// On an object: its inside, or its line.
	i := p.Add(&Object{Kind: Rect, Box: image.Rect(60, 20, 90, 60), Ink: black, Fill: white, Width: 3})
	p.Fill(image.Pt(75, 40), green)
	if o := p.Object(i); o.Fill != green || o.Ink != black {
		t.Fatalf("fill inside a rectangle: %+v", o)
	}
	p.Fill(image.Pt(61, 40), blue)
	if o := p.Object(i); o.Fill != green || o.Ink != blue {
		t.Fatalf("fill on the line of a rectangle: %+v", o)
	}
	want(t, p, 95, 40, white, "the pixels around it")

	// Around an object: it stays what it is, with the new colour under
	// its edge.
	e := p.Add(&Object{Kind: Ellipse, Box: image.Rect(5, 5, 45, 45), Ink: black, Width: 2})
	p.Fill(image.Pt(2, 2), red)
	if len(p.Objects()) != 2 {
		t.Fatalf("filling around an object left %d objects", len(p.Objects()))
	}
	want(t, p, 25, 25, white, "inside the ellipse")
	want(t, p, 2, 80, red, "around the ellipse")
	p.Set(e, p.Object(e).Moved(image.Pt(0, 50)))
	want(t, p, 6, 6, red, "where the corner of its box was")
	if c := at(p, 6, 25); c != red && c != white {
		t.Errorf("under the edge of the ellipse is %v", c)
	}
	// Inside a shape without a fill it is the pixels that are filled.
	p.Fill(image.Pt(25, 75), blue)
	want(t, p, 25, 75, blue, "inside the ellipse")
	want(t, p, 2, 80, red, "around it")
	if len(p.Objects()) != 2 {
		t.Fatalf("filling inside an object left %d objects", len(p.Objects()))
	}
}

func TestSteps(t *testing.T) {
	p := blank(200, 50)
	var ids []*Object
	for n := 0; n < 4; n++ {
		i := p.Add(&Object{Kind: Step, Box: image.Rect(n*40, 0, n*40+30, 30), Ink: red})
		ids = append(ids, p.Object(i))
	}
	numbers := func() []int {
		var out []int
		for _, o := range p.Objects() {
			out = append(out, o.Step)
		}
		return out
	}
	eq := func(a, b []int) bool { return len(a) == len(b) && bytes.Equal(toBytes(a), toBytes(b)) }
	if got := numbers(); !eq(got, []int{1, 2, 3, 4}) {
		t.Fatalf("new steps are %v", got)
	}
	p.Delete(1)
	if got := numbers(); !eq(got, []int{1, 2, 3}) {
		t.Fatalf("after taking off step 2: %v", got)
	}
	p.SetStep(2, 1) // the last one becomes the first
	if got := numbers(); !eq(got, []int{2, 3, 1}) {
		t.Fatalf("after making the last step the first: %v", got)
	}
	p.SetStep(2, 9) // and the last again, no further
	if got := numbers(); !eq(got, []int{1, 2, 3}) {
		t.Fatalf("after making it the last: %v", got)
	}
	p.Undo()
	p.Undo()
	p.Undo()
	if got := numbers(); !eq(got, []int{1, 2, 3, 4}) {
		t.Fatalf("after undo: %v", got)
	}
	// A step that is painted over keeps its number, and so do the others.
	p.Merge(0)
	if got := numbers(); !eq(got, []int{2, 3, 4}) {
		t.Fatalf("after merging step 1: %v", got)
	}
	if i := p.Add(&Object{Kind: Step, Box: image.Rect(160, 0, 190, 30), Ink: red}); p.Object(i).Step != 5 {
		t.Fatalf("the next step is %d", p.Object(i).Step)
	}
	// The number is white on a dark colour.
	want(t, p, 50, 15, red, "the circle of a step")
}

func toBytes(v []int) []byte {
	out := make([]byte, len(v))
	for i, n := range v {
		out[i] = byte(n)
	}
	return out
}

func TestHide(t *testing.T) {
	for _, how := range []Hiding{Pixelate, Blur, BlackOut} {
		p := blank(120, 80)
		// Stripes, which are what is to be hidden.
		for x := 20; x < 100; x += 4 {
			s := p.Stroke(Pencil, black, 2, image.Pt(x, 20))
			s.To(image.Pt(x, 60))
			s.End()
		}
		// And an object that is partly in what is hidden.
		p.Add(&Object{Kind: Text, Box: place(30, 30), Ink: red, Font: Font{Size: 16}, Text: "secret"})
		secret := Pixels(p.Image(), p.Bounds())
		r := image.Rect(10, 10, 110, 70)
		if !p.Hide(r, how) {
			t.Fatal("nothing hidden")
		}
		if len(p.Objects()) != 0 {
			t.Errorf("%d: the object in what is hidden is still an object", how)
		}
		shown := Pixels(p.Image(), p.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X-1; x++ {
				a, b := shown.RGBAAt(x, y), shown.RGBAAt(x+1, y)
				// A square of 20 pixels ends where the next one begins.
				if d := abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B)); d > 200 && (x+1-r.Min.X)%20 != 0 {
					t.Fatalf("%d: a sharp edge is left at %d,%d: %v next to %v", how, x, y, a, b)
				}
			}
		}
		want(t, p, 5, 5, white, "outside what is hidden")
		// No file has what was there.
		for _, format := range []string{FormatPNG, FormatJPEG, FormatBMP} {
			file, err := p.Encode(format)
			if err != nil {
				t.Fatal(err)
			}
			if findChunk(file) != nil {
				t.Errorf("%d: a file without objects has a chunk", how)
			}
			q, err := Decode(file, blocks{})
			if err != nil {
				t.Fatal(err)
			}
			if format != FormatJPEG && !same(q.Image(), shown) {
				t.Errorf("%d: the %s file is not what is shown", how, format)
			}
			if same(q.Image(), secret) {
				t.Errorf("%d: the %s file has the secret", how, format)
			}
		}
		// An object over what is hidden: the pixels under it are in the
		// file, and they are the hidden ones.
		p.Add(&Object{Kind: Rect, Box: image.Rect(0, 0, 120, 80), Ink: blue, Fill: blue, Width: 1})
		file, _ := p.Encode(FormatPNG)
		q, _ := Decode(file, blocks{})
		if len(q.Objects()) != 1 {
			t.Fatalf("%d: the object is not in the file", how)
		}
		q.Delete(0)
		if !same(q.Image(), shown) {
			t.Errorf("%d: under the object is not what was hidden", how)
		}
	}
}

func TestFile(t *testing.T) {
	p := blank(160, 120)
	s := p.Stroke(Brush, green, 5, image.Pt(10, 100))
	s.To(image.Pt(150, 90))
	s.End()
	pasted := image.NewRGBA(image.Rect(0, 0, 20, 10))
	fill(pasted, pasted.Rect, blue)
	pasted.SetRGBA(0, 0, color.RGBA{}) // a gap
	p.Add(&Object{Kind: Rect, Box: image.Rect(10, 10, 60, 50), Ink: red, Fill: white, Width: 3})
	p.Add(&Object{Kind: Ellipse, Box: image.Rect(40, 30, 100, 110), Ink: black, Width: 2})
	p.Add(&Object{Kind: Line, From: image.Pt(5, 5), To: image.Pt(150, 110), Ink: blue, Width: 1})
	p.Add(&Object{Kind: Arrow, From: image.Pt(150, 10), To: image.Pt(100, 60), Ink: red, Width: 4})
	p.Add(&Object{Kind: Highlight, Box: image.Rect(0, 80, 80, 110), Ink: color.RGBA{0xFF, 0xFF, 0, 0xFF}})
	p.Add(&Object{Kind: Text, Box: place(70, 5), Ink: black, Fill: white, Width: 1, Font: Font{Name: "Arial", Size: 12, Bold: true}, Text: "héllo\nyou"})
	p.Add(&Object{Kind: Callout, Box: place(90, 70), To: image.Pt(20, 115), Ink: black, Fill: white, Width: 2, Font: Font{Size: 10, Italic: true}, Text: "here"})
	p.Add(&Object{Kind: Step, Box: image.Rect(120, 20, 144, 44), Ink: blue, Font: Font{Name: "Arial"}})
	p.Add(&Object{Kind: Image, Box: image.Rect(100, 90, 120, 100), Pix: pasted})
	shown := Pixels(p.Image(), p.Bounds())

	file, err := p.Encode(FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	// Any program sees the picture as it shows.
	plain, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if rgba, ok := plain.(*image.RGBA); !ok || !same(rgba, shown) {
		t.Fatalf("another program sees something else: %T", plain)
	}
	// paint4win has the objects again, on the pixels that were under them.
	q, err := Decode(file, blocks{})
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Objects()) != len(p.Objects()) {
		t.Fatalf("%d objects came back, of %d", len(q.Objects()), len(p.Objects()))
	}
	for i, o := range p.Objects() {
		got := *q.Object(i)
		wantO := *o
		if o.Kind == Image {
			if !same(got.Pix, o.Pix) {
				t.Errorf("the pixels of the pasted picture changed")
			}
			got.Pix, wantO.Pix = nil, nil
		}
		if got != wantO {
			t.Errorf("object %d came back as %+v, was %+v", i, got, wantO)
		}
	}
	if !same(q.base, p.base) {
		t.Error("the pixels under the objects did not come back")
	}
	if !same(q.Image(), shown) {
		t.Error("the picture shows something else after opening")
	}
	if q.CanUndo() {
		t.Error("a picture that was opened has nothing to undo")
	}
	// Saving again gives the same file.
	again, _ := q.Encode(FormatPNG)
	if !bytes.Equal(file, again) {
		t.Error("saving what was opened gives another file")
	}

	// A file without objects is a PNG file like any other.
	p.MergeAll()
	flat, _ := p.Encode(FormatPNG)
	if findChunk(flat) != nil || len(flat) >= len(file) {
		t.Error("a file without objects has a chunk")
	}

	// A program that changed the picture and kept the chunk: the objects
	// are not used, the file is what it shows.
	other := blank(160, 120)
	other.Fill(image.Pt(1, 1), red)
	changed, _ := other.Encode(FormatPNG)
	chunk := findChunk(file)
	const end = 12
	var forged []byte
	forged = append(forged, changed[:len(changed)-end]...)
	forged = append(forged, file[bytes.Index(file, []byte(chunkType))-4:][:len(chunk)+12]...)
	forged = append(forged, changed[len(changed)-end:]...)
	if findChunk(forged) == nil {
		t.Fatal("the forged file has no chunk")
	}
	q, err = Decode(forged, blocks{})
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Objects()) != 0 || !same(q.Image(), other.Image()) {
		t.Error("the chunk of other pixels was used")
	}

	// A chunk that makes no sense does no harm.
	for cut := len(chunkMagic); cut < len(chunk); cut += 7 {
		broken := blank(160, 120)
		broken.base = Pixels(shown, shown.Rect)
		broken.restore(chunk[:cut])
		if len(broken.Objects()) != 0 || !same(broken.base, shown) {
			t.Fatalf("a chunk that is cut off at %d was used", cut)
		}
	}
}

// A file has no more of a pasted picture than the picture shows.
func TestFileKeepsNoMoreThanShows(t *testing.T) {
	p := blank(100, 100)
	big := image.NewRGBA(image.Rect(0, 0, 80, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			big.SetRGBA(x, y, color.RGBA{uint8(x * 3), uint8(y * 3), 0x40, 0xFF})
		}
	}
	p.Add(&Object{Kind: Image, Box: image.Rect(60, 60, 140, 140), Pix: big}) // hangs over the edge
	p.Add(&Object{Kind: Image, Box: image.Rect(10, 10, 30, 30), Pix: big})   // made smaller
	p.Add(&Object{Kind: Image, Box: image.Rect(200, 10, 280, 90), Pix: big}) // not on the picture
	p.Add(&Object{Kind: Text, Box: place(300, 0), Font: Font{Size: 10}, Text: "gone"})
	shown := Pixels(p.Image(), p.Bounds())
	file, err := p.Encode(FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Decode(file, blocks{})
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Objects()) != 2 {
		t.Fatalf("%d objects in the file", len(q.Objects()))
	}
	if o := q.Object(0); o.Box != image.Rect(60, 60, 100, 100) || o.Pix.Rect.Size() != image.Pt(40, 40) {
		t.Errorf("what hangs over the edge is in the file: %v, %v", o.Box, o.Pix.Rect)
	}
	if o := q.Object(1); o.Box != image.Rect(10, 10, 30, 30) || o.Pix.Rect.Size() != image.Pt(20, 20) {
		t.Errorf("what was made smaller is larger in the file: %v, %v", o.Box, o.Pix.Rect)
	}
	if !same(q.Image(), shown) {
		t.Error("the picture shows something else after opening")
	}
	// The picture in the window still has all of them.
	if len(p.Objects()) != 4 || p.Object(0).Pix != big {
		t.Error("saving changed the picture")
	}
	// Cropping takes off the picture what is cut off.
	p.Crop(image.Rect(0, 0, 90, 90))
	if len(p.Objects()) != 2 || p.Object(0).Box != image.Rect(60, 60, 90, 90) || p.Object(0).Pix.Rect.Size() != image.Pt(30, 30) {
		t.Errorf("after cropping: %d objects, %v", len(p.Objects()), p.Object(0).Box)
	}
}

func TestLiftAndCrop(t *testing.T) {
	p := blank(100, 100)
	p.Erase(image.Rect(20, 20, 40, 40), red)
	p.Add(&Object{Kind: Rect, Box: image.Rect(30, 30, 60, 60), Ink: blue, Fill: blue, Width: 1})
	i := p.Lift(image.Rect(10, 10, 50, 50), green, false)
	if i != 0 || len(p.Objects()) != 1 || p.Object(i).Kind != Image {
		t.Fatalf("lifted: object %d of %d", i, len(p.Objects()))
	}
	want(t, p, 25, 25, red, "what was lifted is where it was")
	p.Set(i, p.Object(i).Moved(image.Pt(40, 0)))
	want(t, p, 25, 25, green, "what it leaves behind")
	want(t, p, 65, 25, red, "where it went")
	want(t, p, 85, 45, blue, "the part of the object that went with it")
	want(t, p, 55, 55, blue, "the part of the object that stayed")
	for range 2 {
		if !p.Undo() {
			t.Fatal("undo")
		}
	}
	want(t, p, 25, 25, red, "after undo")
	if len(p.Objects()) != 1 || p.Object(0).Kind != Rect {
		t.Fatal("the object is back")
	}
	// A copy leaves everything where it is.
	c := p.Lift(image.Rect(10, 10, 50, 50), green, true)
	if c != 1 || p.Object(0).Kind != Rect {
		t.Fatal("a copy changed the objects")
	}
	want(t, p, 25, 25, red, "under a copy")
	p.Undo()

	if !p.Crop(image.Rect(20, 20, 70, 90)) || p.Bounds() != image.Rect(0, 0, 50, 70) {
		t.Fatalf("cropped to %v", p.Bounds())
	}
	want(t, p, 0, 0, red, "the corner after cropping")
	want(t, p, 30, 30, blue, "the object after cropping")
	if p.Object(0).Box != image.Rect(10, 10, 40, 40) {
		t.Errorf("the object is at %v", p.Object(0).Box)
	}
	p.Undo()
	if p.Bounds() != image.Rect(0, 0, 100, 100) || p.Object(0).Box != image.Rect(30, 30, 60, 60) {
		t.Fatal("undo of cropping")
	}
	if p.Crop(p.Bounds()) || p.Crop(image.Rect(200, 200, 300, 300)) {
		t.Error("nothing to crop")
	}
}

func TestSizes(t *testing.T) {
	p := blank(40, 20)
	p.Erase(image.Rect(0, 0, 10, 10), red)
	p.Add(&Object{Kind: Arrow, From: image.Pt(5, 15), To: image.Pt(35, 15), Ink: blue, Width: 2})
	p.Add(&Object{Kind: Rect, Box: image.Rect(20, 2, 38, 10), Ink: black, Width: 1})
	p.Add(&Object{Kind: Text, Box: place(12, 2), Ink: black, Font: Font{Size: 6}, Text: "t"})
	shown := Pixels(p.Image(), p.Bounds())
	objects := p.Objects()

	if !p.Resize(60, 30, green) {
		t.Fatal("not resized")
	}
	want(t, p, 5, 5, red, "after resizing")
	want(t, p, 50, 25, green, "the new part")
	p.Undo()

	// Four quarters is where it was. The text is pixels after the first.
	if !p.Turn(1) || p.Bounds() != image.Rect(0, 0, 20, 40) {
		t.Fatalf("turned to %v", p.Bounds())
	}
	want(t, p, 15, 5, red, "the left top goes to the right top")
	if got := p.Objects(); len(got) != 2 || got[0].From != image.Pt(4, 5) || got[0].To != image.Pt(4, 35) {
		t.Fatalf("the arrow after a turn: %+v", got[0])
	}
	if got := p.Object(1).Box; got != image.Rect(10, 20, 18, 38) {
		t.Fatalf("the rectangle after a turn: %v", got)
	}
	p.Turn(3)
	if !same(p.Image(), shown) {
		t.Error("a turn and three more is not where it was")
	}
	p.Undo()
	p.Undo()
	if !same(p.Image(), shown) || len(p.Objects()) != 3 || p.Objects()[2] != objects[2] {
		t.Fatal("undo of turning")
	}
	p.Turn(2)
	p.Turn(-2)
	if !same(p.Image(), shown) {
		t.Error("upside down twice is not where it was")
	}
	for _, down := range []bool{false, true} {
		p.Flip(down)
		p.Flip(down)
		if !same(p.Image(), shown) {
			t.Errorf("mirrored twice (down %v) is not where it was", down)
		}
	}
	p.Flip(false)
	want(t, p, 35, 5, red, "mirrored")
	want(t, p, 5, 5, white, "mirrored")
	p.Flip(true)
	want(t, p, 35, 15, red, "mirrored top to bottom")

	p = blank(40, 20)
	p.Add(&Object{Kind: Rect, Box: image.Rect(10, 5, 30, 15), Ink: black, Fill: red, Width: 2})
	p.Add(&Object{Kind: Text, Box: place(2, 2), Ink: black, Font: Font{Size: 6}, Text: "t"})
	if !p.Scale(80, 40) || p.Bounds() != image.Rect(0, 0, 80, 40) {
		t.Fatal("not scaled")
	}
	if o := p.Object(0); o.Box != image.Rect(20, 10, 60, 30) || o.Width != 4 {
		t.Errorf("the rectangle after scaling: %v, width %d", o.Box, o.Width)
	}
	if o := p.Object(1); o.Font.Size != 12 || o.Box.Min != image.Pt(4, 4) || o.Box.Dy() != 12+2 {
		t.Errorf("the text after scaling: %+v", o)
	}
	want(t, p, 40, 20, red, "inside the rectangle after scaling")
	if p.Scale(80, 40) || p.Resize(1<<14, 1<<14, white) {
		t.Error("a size that is the same, or too large")
	}
}

func TestHandles(t *testing.T) {
	box := &Object{Kind: Rect, Box: image.Rect(10, 10, 50, 30)}
	if h := box.Handles(); len(h) != 8 || h[0] != image.Pt(10, 10) || h[4] != image.Pt(50, 30) || h[1] != image.Pt(30, 10) {
		t.Fatalf("the handles of a box: %v", h)
	}
	if got := box.Reshaped(handleRightBottom, image.Pt(70, 45), false).Box; got != image.Rect(10, 10, 70, 45) {
		t.Errorf("pulled at the right bottom: %v", got)
	}
	if got := box.Reshaped(handleLeft, image.Pt(0, 99), false).Box; got != image.Rect(0, 10, 50, 30) {
		t.Errorf("pulled at the left: %v", got)
	}
	// Past the other side it is turned over, not empty.
	if got := box.Reshaped(handleLeftTop, image.Pt(60, 40), false).Box; got != image.Rect(50, 30, 60, 40) {
		t.Errorf("pulled past the other corner: %v", got)
	}
	// The same shape, twice as large.
	if got := box.Reshaped(handleRightBottom, image.Pt(90, 31), true).Box; got != image.Rect(10, 10, 90, 50) {
		t.Errorf("pulled with the shape kept: %v", got)
	}
	if got := box.Reshaped(handleBottom, image.Pt(0, 50), true).Box; got != image.Rect(-10, 10, 70, 50) {
		t.Errorf("pulled at the bottom with the shape kept: %v", got)
	}
	step := &Object{Kind: Step, Box: image.Rect(0, 0, 20, 20)}
	if h := step.Handles(); len(h) != 4 {
		t.Fatalf("the handles of a step: %v", h)
	}
	if got := step.Reshaped(2, image.Pt(40, 25), false).Box; got != image.Rect(0, 0, 40, 40) {
		t.Errorf("a step stays round: %v", got)
	}
	line := &Object{Kind: Arrow, From: image.Pt(10, 10), To: image.Pt(50, 10)}
	if got := line.Reshaped(1, image.Pt(40, 44), false); got.To != image.Pt(40, 44) || got.From != line.From {
		t.Errorf("the end of an arrow: %+v", got)
	}
	if got := line.Reshaped(1, image.Pt(60, 14), true); got.To != image.Pt(60, 10) {
		t.Errorf("an arrow that is kept level: %v", got.To)
	}
	if got := line.Reshaped(0, image.Pt(22, 40), true); got.From != image.Pt(20, 40) {
		t.Errorf("an arrow that is kept slanting: %v", got.From)
	}
	if got := Snap(image.Pt(0, 0), image.Pt(3, -40)); got != image.Pt(0, -40) {
		t.Errorf("snapped upright: %v", got)
	}
	if got := Square(image.Pt(10, 10), image.Pt(30, 0)); got != image.Pt(30, -10) {
		t.Errorf("a square: %v", got)
	}
	if got := Between(Ellipse, image.Pt(30, 30), image.Pt(10, 20)).Box; got != image.Rect(10, 20, 31, 31) {
		t.Errorf("a box between two points: %v", got)
	}
	text := &Object{Kind: Text}
	if text.Handles() != nil || text.Reshaped(0, image.Pt(5, 5), false) != text {
		t.Error("a text has no handles")
	}
}

func TestObjectAt(t *testing.T) {
	p := blank(100, 100)
	hollow := p.Add(&Object{Kind: Rect, Box: image.Rect(10, 10, 90, 90), Ink: black, Width: 2})
	inside := p.Add(&Object{Kind: Ellipse, Box: image.Rect(30, 30, 70, 70), Ink: red, Fill: red, Width: 1})
	if got := p.ObjectAt(image.Pt(50, 50), 2); got != inside {
		t.Errorf("in the ellipse: %d", got)
	}
	if got := p.ObjectAt(image.Pt(20, 50), 2); got != -1 {
		t.Errorf("inside a rectangle without a fill: %d", got)
	}
	if got := p.ObjectAt(image.Pt(13, 50), 2); got != hollow {
		t.Errorf("near the line of the rectangle: %d", got)
	}
	if got := p.ObjectAt(image.Pt(13, 50), 0); got != -1 {
		t.Errorf("next to the line of the rectangle, without reach: %d", got)
	}
	top := p.Raise(hollow)
	if top != 1 || p.Object(1).Kind != Rect || p.Lower(top) != 0 || p.Object(0).Kind != Rect {
		t.Error("raising and lowering")
	}
	// An object that is partly off the picture.
	off := p.Add(&Object{Kind: Rect, Box: image.Rect(80, 80, 300, 300), Ink: blue, Fill: blue, Width: 1})
	if got := p.ObjectAt(image.Pt(95, 95), 0); got != off {
		t.Errorf("an object that hangs over the edge: %d", got)
	}
	p.Set(off, p.Object(off).Moved(image.Pt(-70, -70)))
	want(t, p, 12, 12, blue, "moved back on the picture")
	want(t, p, 99, 99, blue, "all of it is drawn")
}

func TestPack(t *testing.T) {
	pix := image.NewRGBA(image.Rect(0, 0, 3, 2))
	fill(pix, pix.Rect, red)
	for _, o := range []*Object{
		{Kind: Arrow, From: image.Pt(1, 2), To: image.Pt(30, 40), Ink: red, Width: 3},
		{Kind: Callout, Box: image.Rect(5, 5, 60, 30), To: image.Pt(80, 90), Ink: black, Fill: white, Width: 2, Font: Font{Name: "Arial", Size: 12}, Text: "a\nb"},
		{Kind: Step, Box: image.Rect(5, 5, 25, 25), Ink: blue, Step: 3, Font: Font{Name: "Arial"}},
		{Kind: Image, Box: image.Rect(4, 4, 10, 8), Pix: pix},
	} {
		got := Unpack(Pack(o))
		if got == nil {
			t.Fatalf("%+v does not come back", o)
		}
		if o.Kind == Image {
			if got.Box != o.Box || !same(got.Pix, o.Pix) {
				t.Errorf("a picture came back as %+v", got)
			}
			continue
		}
		if *got != *o {
			t.Errorf("%+v came back as %+v", o, got)
		}
	}
	if Pack(&Object{Kind: Image, Box: image.Rect(0, 0, 2, 2)}) != nil {
		t.Error("a picture without pixels is something")
	}
	for _, data := range []string{"", "{", `{"kind":"mud"}`, `{"kind":"line"}`, `{"kind":"text","box":[0,0,5,5],"ink":"#000000"}`} {
		if Unpack([]byte(data)) != nil {
			t.Errorf("%q is an object", data)
		}
	}
}

func TestDIB(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 5, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(40 * x), uint8(70 * y), uint8(9 * x * y), 0xFF})
		}
	}
	// What is taken from a larger picture comes back the same.
	large := image.NewRGBA(image.Rect(0, 0, 9, 9))
	part := large.SubImage(image.Rect(2, 3, 7, 6)).(*image.RGBA)
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			part.SetRGBA(2+x, 3+y, img.RGBAAt(x, y))
		}
	}
	for _, src := range []*image.RGBA{img, part} {
		got, err := FromDIB(DIB(src))
		if err != nil || !same(got, img) {
			t.Fatalf("a picture does not come back: %v", err)
		}
	}
	// Four bytes for a pixel, the rows from the top down, as a screenshot
	// is: with the bits of the colours told after the header.
	le := binary.LittleEndian
	data := make([]byte, 40+12+5*3*4)
	le.PutUint32(data, 40)
	le.PutUint32(data[4:], 5)
	le.PutUint32(data[8:], uint32(0xFFFFFFFD)) // -3
	le.PutUint16(data[12:], 1)
	le.PutUint16(data[14:], 32)
	le.PutUint32(data[16:], 3)
	le.PutUint32(data[40:], 0xFF0000)
	le.PutUint32(data[44:], 0xFF00)
	le.PutUint32(data[48:], 0xFF)
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			c := img.RGBAAt(x, y)
			copy(data[52+(y*5+x)*4:], []byte{c.B, c.G, c.R, 0}) // the fourth byte says nothing
		}
	}
	if got, err := FromDIB(data); err != nil || !same(got, img) {
		t.Fatalf("a screenshot does not come back: %v", err)
	}
	// Two colours, a bit for a pixel.
	data = make([]byte, 40+8+2*4)
	le.PutUint32(data, 40)
	le.PutUint32(data[4:], 10)
	le.PutUint32(data[8:], 2)
	le.PutUint16(data[12:], 1)
	le.PutUint16(data[14:], 1)
	copy(data[40:], []byte{0, 0, 0xFF, 0, 0xFF, 0, 0, 0}) // red and blue
	data[48], data[49] = 0b10000000, 0b01000000           // the lowest row: blue first, and the tenth pixel
	got, err := FromDIB(data)
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 10; x++ {
		want := red
		if x == 0 || x == 9 {
			want = blue
		}
		if got.RGBAAt(x, 1) != want || got.RGBAAt(x, 0) != red {
			t.Fatalf("with two colours: %v and %v at %d", got.RGBAAt(x, 0), got.RGBAAt(x, 1), x)
		}
	}
	for _, bad := range [][]byte{nil, data[:30], data[:50], DIB(img)[:45]} {
		if _, err := FromDIB(bad); err == nil {
			t.Errorf("%d bytes are a picture", len(bad))
		}
	}
	huge := DIB(img)
	le.PutUint32(huge[4:], 60000)
	le.PutUint32(huge[8:], 60000)
	if _, err := FromDIB(huge); err != ErrTooLarge {
		t.Errorf("a huge picture: %v", err)
	}
}
