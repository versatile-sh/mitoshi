// Package card draws the picture that a link to a run, a pull request or a repository shows when somebody shares it, and writes the words beside it.
package card

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/color"
	"image/png"
	"sync"
)

// Width and Height are the size of every picture.
const (
	Width  = 1200
	Height = 630
)

const look = 1

// Fact is a short fact with its name, for the places that show one beside the words.
type Fact struct{ Name, Value string }

// Card is what a link shows: the words, the colour of the result as #rrggbb, at most two facts, and the picture.
type Card struct {
	Title string
	Text  string
	Alt   string
	Color string
	Facts []Fact
	drawn poster
}

// Mark names the picture by all that it shows, so another picture has another mark.
func (c Card) Mark() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d %+v", look, c.drawn))
	return hex.EncodeToString(sum[:8])
}

var (
	canvases = sync.Pool{New: func() any { return newCanvas() }}
	buffers  pngBuffers
)

type pngBuffers struct{ sync.Pool }

func (p *pngBuffers) Get() *png.EncoderBuffer {
	b, _ := p.Pool.Get().(*png.EncoderBuffer)
	return b
}

func (p *pngBuffers) Put(b *png.EncoderBuffer) { p.Pool.Put(b) }

// PNG draws the picture.
func (c Card) PNG() ([]byte, error) {
	paper := canvases.Get().(*canvas)
	defer canvases.Put(paper)
	paper.clear(ground)
	c.drawn.draw(paper)
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression, BufferPool: &buffers}
	if err := enc.Encode(&out, paper.img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func webColor(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
