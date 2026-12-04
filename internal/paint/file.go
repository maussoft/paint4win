package paint

// A picture is saved as an ordinary PNG file: the picture as it shows,
// which every program opens. What makes it a picture of paint4win is one
// chunk more in that file, of the type "paNT". PNG lets a file have chunks
// that a program does not know, and tells in the letters of the type what
// to do with them: the small "p" says that the file can be shown without
// it, the small "a" that it is not a chunk of the standard, and the
// capital "T" that it goes with these pixels, so a program that changes
// the picture and does not know the chunk is to leave it out.
//
// The chunk holds, compressed:
//
//   - a sum of the pixels of the file. When another program did change the
//     picture and kept the chunk, the sum is not that of the pixels and the
//     chunk is not used: the file is opened as the picture that it shows.
//   - the objects.
//   - the pixels that are under the objects, as what they differ from the
//     pixels of the file, which is nothing wherever no object is drawn.
//
// What is not in the chunk: anything that was hidden with Hide or painted
// over, the steps that Undo takes back, an object that is not on the
// picture, and of a pasted picture what hangs over the edge and what it
// was before it was made smaller.

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // the kinds of files that are opened
	"image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// The file formats that a picture is saved in. Only PNG keeps the
// objects.
const (
	FormatPNG  = "png"
	FormatJPEG = "jpeg"
	FormatBMP  = "bmp"
)

// JPEGQuality is the quality of a JPEG file.
const JPEGQuality = 90

const (
	chunkType  = "paNT"
	chunkMagic = "paint4win\x00"
	chunkMake  = 1 // the version of what is in the chunk

	maxObjects = 10000
	maxText    = 1 << 16
	maxPlace   = 1 << 20 // how far from 0, 0 an object can be
)

var pngStart = []byte("\x89PNG\r\n\x1a\n")

// ErrTooLarge tells that a picture has more pixels than paint4win takes.
var ErrTooLarge = errors.New("The picture is too large.")

// FormatOf returns the format that goes with the name of a file: JPEG for
// a name that ends in .jpg or .jpeg, BMP for one that ends in .bmp, and
// PNG for every other name.
func FormatOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".jpe", ".jfif":
		return FormatJPEG
	case ".bmp", ".dib":
		return FormatBMP
	}
	return FormatPNG
}

// fileObject is an object as it is in a file.
type fileObject struct {
	Kind  string  `json:"kind"`
	Box   *[4]int `json:"box,omitempty"`
	From  *[2]int `json:"from,omitempty"`
	To    *[2]int `json:"to,omitempty"`
	Ink   string  `json:"ink,omitempty"`  // as #RRGGBB
	Fill  string  `json:"fill,omitempty"` // none when it is not there
	Width int     `json:"width,omitempty"`
	Text  string  `json:"text,omitempty"`
	Font  *Font   `json:"font,omitempty"`
	Step  int     `json:"step,omitempty"`
	Pix   []byte  `json:"pix,omitempty"` // a PNG file
}

// fileData is what the chunk holds, before the pixels under the objects.
type fileData struct {
	Sum     string       `json:"sum"`
	Under   [4]int       `json:"under"` // the rectangle of the pixels that follow
	Objects []fileObject `json:"objects"`
}

var kindNames = map[Kind]string{Line: "line", Arrow: "arrow", Rect: "rectangle", Ellipse: "ellipse",
	Highlight: "highlight", Text: "text", Callout: "callout", Step: "step", Image: "picture"}

func hexColor(c color.RGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

func parseColor(s string) (color.RGBA, bool) {
	var c color.RGBA
	if len(s) != 7 || s[0] != '#' {
		return c, false
	}
	b, err := hex.DecodeString(s[1:])
	if err != nil {
		return c, false
	}
	return color.RGBA{b[0], b[1], b[2], 0xFF}, true
}

// sum returns a sum of pixels that is another one for other pixels.
func sum(img *image.RGBA) string {
	h := sha256.New()
	binary.Write(h, binary.BigEndian, [2]uint32{uint32(img.Rect.Dx()), uint32(img.Rect.Dy())})
	rgb := make([]byte, img.Rect.Dx()*3)
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		row := img.Pix[img.PixOffset(img.Rect.Min.X, y):]
		for x := 0; x*3 < len(rgb); x++ {
			copy(rgb[x*3:x*3+3], row[x*4:])
		}
		h.Write(rgb)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// saved returns an object as it goes to a file: of a pasted picture no
// more than the picture shows of it. What hangs over the edge is cut off,
// and one that was made smaller is no larger than it is shown.
func (p *Picture) saved(o *Object) *Object {
	o = p.clipped(o)
	if o.Kind != Image || o.Pix == nil {
		return o
	}
	w, h := min(o.Box.Dx(), o.Pix.Rect.Dx()), min(o.Box.Dy(), o.Pix.Rect.Dy())
	if w == o.Pix.Rect.Dx() && h == o.Pix.Rect.Dy() {
		return o
	}
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(small, small.Rect, o.Pix, o.Pix.Rect, xdraw.Src, nil)
	return o.with(func(n *Object) { n.Pix = small })
}

// fileOf makes of an object what a file has of it. It reports false for a
// pasted picture without pixels, which is nothing.
func fileOf(o *Object) (fileObject, bool, error) {
	f := fileObject{Kind: kindNames[o.Kind], Ink: hexColor(o.Ink), Width: o.Width, Text: o.Text, Step: o.Step}
	if o.boxed() {
		f.Box = &[4]int{o.Box.Min.X, o.Box.Min.Y, o.Box.Max.X, o.Box.Max.Y}
	} else {
		f.From = &[2]int{o.From.X, o.From.Y}
	}
	if !o.boxed() || o.Kind == Callout {
		f.To = &[2]int{o.To.X, o.To.Y}
	}
	if o.Fill.A != 0 {
		f.Fill = hexColor(o.Fill)
	}
	if o.Lettered() || o.Kind == Step {
		font := o.Font
		f.Font = &font
	}
	if o.Kind == Image {
		if o.Pix == nil {
			return f, false, nil
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, o.Pix); err != nil {
			return f, false, err
		}
		f.Pix, f.Ink = buf.Bytes(), ""
	}
	return f, true, nil
}

// Pack returns an object as bytes, for the clipboard, or nil when there
// is nothing to it.
func Pack(o *Object) []byte {
	f, ok, err := fileOf(o)
	if err != nil || !ok {
		return nil
	}
	data, err := json.Marshal(f)
	if err != nil {
		return nil
	}
	return data
}

// Unpack returns the object that bytes of Pack are, or nil when they
// make no sense.
func Unpack(data []byte) *Object {
	var f fileObject
	if json.Unmarshal(data, &f) != nil {
		return nil
	}
	o, ok := f.object()
	if !ok {
		return nil
	}
	return o
}

// chunk makes what the chunk of a file holds, for the pixels that the file
// shows. It returns nil when there are no objects to keep.
func (p *Picture) chunk(flat *image.RGBA) ([]byte, error) {
	data := fileData{Sum: sum(flat)}
	var under image.Rectangle
	for _, o := range p.objects {
		if !o.Bounds().Overlaps(p.base.Rect) {
			continue
		}
		o = p.saved(o)
		f, ok, err := fileOf(o)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		data.Objects = append(data.Objects, f)
		under = under.Union(o.Bounds().Intersect(p.base.Rect))
	}
	if len(data.Objects) == 0 {
		return nil, nil
	}
	data.Under = [4]int{under.Min.X, under.Min.Y, under.Max.X, under.Max.Y}
	text, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	out := bytes.NewBufferString(chunkMagic)
	out.WriteByte(chunkMake)
	z := zlib.NewWriter(out)
	binary.Write(z, binary.BigEndian, uint32(len(text)))
	z.Write(text)
	// What the pixels under the objects differ from those of the file.
	row := make([]byte, under.Dx()*3)
	for y := under.Min.Y; y < under.Max.Y; y++ {
		was := p.base.Pix[p.base.PixOffset(under.Min.X, y):]
		shows := flat.Pix[flat.PixOffset(under.Min.X, y):]
		for x := 0; x*3 < len(row); x++ {
			row[x*3], row[x*3+1], row[x*3+2] = was[x*4]-shows[x*4], was[x*4+1]-shows[x*4+1], was[x*4+2]-shows[x*4+2]
		}
		z.Write(row)
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Encode makes a file of the picture as it shows. A PNG file has the
// objects in it as well, for paint4win to open it with. A JPEG and a BMP
// file have not.
func (p *Picture) Encode(format string) ([]byte, error) {
	flat := p.Image()
	var buf bytes.Buffer
	switch format {
	case FormatJPEG:
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: JPEGQuality}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case FormatBMP:
		if err := bmp.Encode(&buf, flat); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	if err := png.Encode(&buf, flat); err != nil {
		return nil, err
	}
	file := buf.Bytes()
	data, err := p.chunk(flat)
	if err != nil || data == nil {
		return file, err
	}
	// The chunk goes before the last one, which ends the file: its length,
	// its type, what it holds and a sum of the type and of what it holds.
	const end = 12
	if len(file) < len(pngStart)+end || string(file[len(file)-8:len(file)-4]) != "IEND" {
		return nil, errors.New("The PNG file has no end.")
	}
	out := make([]byte, 0, len(file)+len(data)+12)
	out = append(out, file[:len(file)-end]...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
	out = append(out, chunkType...)
	out = append(out, data...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[len(out)-len(data)-4:]))
	return append(out, file[len(file)-end:]...), nil
}

// findChunk returns what the chunk of paint4win in a PNG file holds, or
// nil when the file has none.
func findChunk(file []byte) []byte {
	if !bytes.HasPrefix(file, pngStart) {
		return nil
	}
	for at := len(pngStart); at+12 <= len(file); {
		size := int(binary.BigEndian.Uint32(file[at:]))
		if size < 0 || at+12+size > len(file) {
			return nil
		}
		kind, data := string(file[at+4:at+8]), file[at+8:at+8+size]
		if kind == chunkType && crc32.ChecksumIEEE(file[at+4:at+8+size]) == binary.BigEndian.Uint32(file[at+8+size:]) {
			return data
		}
		if kind == "IEND" {
			return nil
		}
		at += 12 + size
	}
	return nil
}

// Decode makes a picture of a file: PNG, JPEG, GIF, BMP, TIFF or WebP. A
// PNG file that paint4win saved has its objects again. Of a file with
// more than one picture it is the first, and where a picture has gaps it
// is white.
func Decode(file []byte, t Typesetter) (*Picture, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
		return nil, ErrTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	p := New(img, t)
	switch format {
	case "jpeg":
		// A photo is the way the camera was held.
		if o := Orientation(bytes.NewReader(file)); o > 1 {
			p.base = orient(p.base, o)
			p.fresh()
		}
	case "png":
		if data := findChunk(file); data != nil {
			p.restore(data)
		}
	}
	return p, nil
}

// restore gives a picture that was made of the pixels of a PNG file the
// objects of the chunk of that file, and under them the pixels that the
// chunk has. Nothing changes when the chunk is not of these pixels, or
// makes no sense.
func (p *Picture) restore(chunk []byte) {
	rest, ok := bytes.CutPrefix(chunk, []byte(chunkMagic))
	if !ok || len(rest) < 1 || rest[0] != chunkMake {
		return
	}
	z, err := zlib.NewReader(bytes.NewReader(rest[1:]))
	if err != nil {
		return
	}
	defer z.Close()
	var size uint32
	if binary.Read(z, binary.BigEndian, &size) != nil || size > 1<<30 {
		return
	}
	text, err := io.ReadAll(io.LimitReader(z, int64(size)))
	if err != nil || len(text) != int(size) {
		return
	}
	var data fileData
	if json.Unmarshal(text, &data) != nil || data.Sum != sum(p.base) || len(data.Objects) > maxObjects {
		return
	}
	under := image.Rect(data.Under[0], data.Under[1], data.Under[2], data.Under[3])
	if !under.In(p.base.Rect) || under != under.Canon() {
		return
	}
	diff, err := io.ReadAll(io.LimitReader(z, int64(under.Dx()*under.Dy()*3)+1))
	if err != nil || len(diff) != under.Dx()*under.Dy()*3 {
		return
	}
	var objects []*Object
	for _, f := range data.Objects {
		o, ok := f.object()
		if !ok {
			return
		}
		objects = append(objects, p.fit(o))
	}
	for y := under.Min.Y; y < under.Max.Y; y++ {
		row := p.base.Pix[p.base.PixOffset(under.Min.X, y):]
		for x := 0; x < under.Dx(); x++ {
			row[x*4], row[x*4+1], row[x*4+2] = row[x*4]+diff[0], row[x*4+1]+diff[1], row[x*4+2]+diff[2]
			diff = diff[3:]
		}
	}
	p.objects = objects
	p.fresh()
}

// object makes an object of what a file has of it. It reports whether
// that makes sense.
func (f *fileObject) object() (*Object, bool) {
	o := &Object{Kind: -1, Text: f.Text, Step: f.Step}
	for kind, name := range kindNames {
		if name == f.Kind {
			o.Kind = kind
		}
	}
	near := func(v ...int) bool {
		for _, n := range v {
			if n < -maxPlace || n > maxPlace {
				return false
			}
		}
		return true
	}
	if o.Kind < 0 || len(f.Text) > maxText || !utf8.ValidString(f.Text) {
		return nil, false
	}
	if o.boxed() {
		if f.Box == nil || !near(f.Box[:]...) {
			return nil, false
		}
		o.Box = image.Rect(f.Box[0], f.Box[1], f.Box[2], f.Box[3])
		if o.Box.Empty() {
			return nil, false
		}
	} else {
		if f.From == nil || !near(f.From[:]...) {
			return nil, false
		}
		o.From = image.Pt(f.From[0], f.From[1])
	}
	if !o.boxed() || o.Kind == Callout {
		if f.To == nil || !near(f.To[:]...) {
			return nil, false
		}
		o.To = image.Pt(f.To[0], f.To[1])
	}
	if o.Kind == Image {
		cfg, err := png.DecodeConfig(bytes.NewReader(f.Pix))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
			return nil, false
		}
		img, err := png.Decode(bytes.NewReader(f.Pix))
		if err != nil {
			return nil, false
		}
		o.Pix = image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
		draw.Draw(o.Pix, o.Pix.Rect, img, img.Bounds().Min, draw.Src)
		return o, true
	}
	var ok bool
	if o.Ink, ok = parseColor(f.Ink); !ok {
		return nil, false
	}
	if f.Fill != "" {
		if o.Fill, ok = parseColor(f.Fill); !ok {
			return nil, false
		}
	}
	o.Width = max(0, min(f.Width, MaxWidth))
	if f.Font != nil {
		o.Font = *f.Font
		o.Font.Size = max(0, min(o.Font.Size, MaxFontSize))
		if len(o.Font.Name) > 64 || !utf8.ValidString(o.Font.Name) {
			return nil, false
		}
	} else if o.Lettered() {
		return nil, false
	}
	if o.Kind == Step {
		o.Step = max(1, min(o.Step, maxObjects))
	}
	return o, true
}
