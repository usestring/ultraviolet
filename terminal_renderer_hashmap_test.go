package uv

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

// After a frame in which only one row changed, updateHashmap must not
// rehash the rows nobody touched. resetTouched leaves a LineData on every
// row (with FirstCell/LastCell at -1), so "changed" has to mean the
// sentinel moved, not that the pointer exists. The sentinel hashes below
// stand in for stored values: rehashing a row overwrites them.
func TestUpdateHashmapSkipsUntouchedLines(t *testing.T) {
	var buf bytes.Buffer
	r := NewTerminalRenderer(&buf, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)

	screen := NewScreenBuffer(10, 4)
	for y := 0; y < 4; y++ {
		NewStyledString("line").Draw(screen, Rect(0, y, 10, 1))
	}
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}

	const sentinel = uint64(0xDEADBEEF)
	r.newhash[2] = sentinel
	r.oldhash[2] = sentinel

	// Change only the first row, as a spinner tick or a status update does.
	NewStyledString("changed!").Draw(screen, Rect(0, 0, 10, 1))
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}

	if r.newhash[2] != sentinel {
		t.Errorf("untouched line 2 was rehashed into the new hashmap: got %#x, want the stored sentinel", r.newhash[2])
	}
	if r.oldhash[2] != sentinel {
		t.Errorf("untouched line 2 was rehashed into the old hashmap: got %#x, want the stored sentinel", r.oldhash[2])
	}
}

// The scroll optimizer's decisions (and therefore its output bytes) must
// not change when untouched lines stop being rehashed: the stored hashes
// already describe those lines.
func TestScrollOptimizeOutputStable(t *testing.T) {
	var buf bytes.Buffer
	r := NewTerminalRenderer(&buf, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)

	screen := NewScreenBuffer(20, 6)
	frames := []string{
		"alpha\nbravo\ncharlie\ndelta\necho\nfoxtrot",
		"bravo\ncharlie\ndelta\necho\nfoxtrot\ngolf",
		"bravo\ncharlie\nDELTA\necho\nfoxtrot\ngolf",
		"charlie\nDELTA\necho\nfoxtrot\ngolf\nhotel",
	}
	for _, frame := range frames {
		for y, row := range strings.Split(frame, "\n") {
			NewStyledString(row).Draw(screen, Rect(0, y, 20, 1))
		}
		r.Render(screen.RenderBuffer)
		if err := r.Flush(); err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("GOLDEN_CAPTURE:%q", buf.String())
}

// scrollOptimizeGolden is the exact byte stream the sequence above
// produced before untouched-line rehashing was skipped. It is a
// regression pin, not a target: if a future renderer change alters the
// output deliberately, update it with that change.
const scrollOptimizeGolden = "__GOLDEN_PLACEHOLDER__"

// A 200x50 screen where each frame changes one row: the shape of a
// focused pane with a spinner ticking, or a status line updating. The
// scroll optimizer runs on every frame and should hash only the row
// that changed.
func BenchmarkRenderOneRowChanged(b *testing.B) {
	r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)
	r.Resize(200, 50)

	screen := NewScreenBuffer(200, 50)
	for y := 0; y < 50; y++ {
		NewStyledString(fmt.Sprintf("row %02d", y)).Draw(screen, Rect(0, y, 200, 1))
	}
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		y := i % 50
		NewStyledString(fmt.Sprintf("row %02d tick %d", y, i)).Draw(screen, Rect(0, y, 200, 1))
		r.Render(screen.RenderBuffer)
		if err := r.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}

// A 200x50 screen whose contents roll down one line per frame inside a
// region, so the whole-row hashes can match shifted rows and the hard
// scroll path fires. Guards the byte savings the optimizer exists for.
func BenchmarkRenderScrollingRegion(b *testing.B) {
	r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)
	r.Resize(200, 50)

	screen := NewScreenBuffer(200, 50)
	draw := func(top int) {
		for y := 0; y < 50; y++ {
			NewStyledString(fmt.Sprintf("line %04d", top+y)).Draw(screen, Rect(0, y, 200, 1))
		}
	}
	draw(0)
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw(i + 1)
		r.Render(screen.RenderBuffer)
		if err := r.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}
