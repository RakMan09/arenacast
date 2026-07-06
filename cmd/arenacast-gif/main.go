// Command arenacast-gif renders a real ArenaCast match to an animated GIF using
// the actual demo engine (sim + odds). It is used to produce the README demo
// clip: genuine simulation frames with the live odds board, not a mockup.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"log"
	"math"
	"os"
	"sort"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"arenacast/server/demo"
)

var (
	bg      = color.RGBA{0x0b, 0x0e, 0x14, 0xff}
	panelBg = color.RGBA{0x0f, 0x15, 0x1f, 0xff}
	ringCol = color.RGBA{0x2b, 0x35, 0x43, 0xff}
	textCol = color.RGBA{0xe6, 0xed, 0xf3, 0xff}
	muted   = color.RGBA{0x8b, 0x98, 0xa5, 0xff}
	accent  = color.RGBA{0x4a, 0xde, 0x80, 0xff}
	barBg   = color.RGBA{0x1f, 0x27, 0x33, 0xff}
)

// Distinct colors for players; player 0 (the "featured" player) is the accent.
var playerColors = []color.RGBA{
	{0x4a, 0xde, 0x80, 0xff}, // green
	{0x60, 0xa5, 0xfa, 0xff}, // blue
	{0xf5, 0x9e, 0x0b, 0xff}, // amber
	{0xf8, 0x71, 0x71, 0xff}, // red
	{0xa7, 0x8b, 0xfa, 0xff}, // violet
	{0x22, 0xd3, 0xee, 0xff}, // cyan
}

func main() {
	out := flag.String("out", "docs/demo.gif", "output GIF path")
	width := flag.Int("w", 560, "width in px")
	height := flag.Int("h", 360, "height in px")
	frames := flag.Int("frames", 150, "number of frames")
	fps := flag.Int("fps", 20, "frames per second")
	players := flag.Int("players", 4, "players per match")
	seed := flag.Int64("seed", 7, "RNG seed")
	flag.Parse()

	eng := demo.New(demo.Options{Players: *players, Human: false, Seed: *seed, RestartDelay: 1.2})
	cfg := eng.ConfigView()

	dt := 1.0 / float64(*fps)
	delay := 100 / *fps // GIF delay is in 100ths of a second

	g := &gif.GIF{LoopCount: 0}
	for i := 0; i < *frames; i++ {
		eng.Step(dt)
		st := eng.State()
		rgba := renderFrame(*width, *height, cfg, st)
		g.Image = append(g.Image, toPaletted(rgba))
		g.Delay = append(g.Delay, delay)
	}

	f, err := os.Create(*out)
	if err != nil {
		log.Fatalf("create %s: %v", *out, err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, g); err != nil {
		log.Fatalf("encode gif: %v", err)
	}
	log.Printf("wrote %s (%d frames, %dx%d)", *out, len(g.Image), *width, *height)
}

func toPaletted(src *image.RGBA) *image.Paletted {
	b := src.Bounds()
	p := image.NewPaletted(b, palette.Plan9)
	draw.Draw(p, b, src, b.Min, draw.Src)
	return p
}

func renderFrame(w, h int, cfg demo.ConfigView, st demo.State) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Bounds(), bg)

	// Layout: square arena on the left, odds panel on the right.
	pad := 12
	arenaSize := h - 2*pad
	if arenaSize > w-180 {
		arenaSize = w - 180
	}
	arenaRect := image.Rect(pad, pad, pad+arenaSize, pad+arenaSize)
	fillRoundish(img, arenaRect, panelBg)

	cx := float64(arenaRect.Min.X+arenaRect.Max.X) / 2
	cy := float64(arenaRect.Min.Y+arenaRect.Max.Y) / 2
	scale := (float64(arenaSize)/2 - 8) / cfg.ArenaRadius

	strokeCircle(img, cx, cy, cfg.ArenaRadius*scale, ringCol, 2)

	byID := map[string]demo.PlayerView{}
	colorByID := map[string]color.RGBA{}
	idx := 0
	for _, p := range st.Players {
		byID[p.ID] = p
		colorByID[p.ID] = playerColors[idx%len(playerColors)]
		idx++
	}

	for _, p := range st.Players {
		col := colorByID[p.ID]
		px := cx + p.Pos.X*scale
		py := cy + p.Pos.Y*scale
		r := cfg.PlayerRadius * scale
		if !p.Alive {
			col = dim(col, 0.3)
		}
		fillCircle(img, px, py, r, col)
		if p.Alive {
			// Health bar above the player.
			hf := math.Max(0, p.Health/cfg.MaxHealth)
			bw := r * 2
			hbRect := image.Rect(int(px-r), int(py-r-8), int(px+r), int(py-r-4))
			fill(img, hbRect, barBg)
			hcol := color.RGBA{0x22, 0xc5, 0x5e, 0xff}
			if hf <= 0.3 {
				hcol = color.RGBA{0xef, 0x44, 0x44, 0xff}
			}
			fill(img, image.Rect(hbRect.Min.X, hbRect.Min.Y, hbRect.Min.X+int(bw*hf), hbRect.Max.Y), hcol)
		}
	}

	// Title.
	drawText(img, arenaRect.Min.X+6, arenaRect.Min.Y+16, "ArenaCast", accent)
	drawText(img, arenaRect.Min.X+80, arenaRect.Min.Y+16, "live demo", muted)

	// Odds panel.
	panelX := arenaRect.Max.X + 14
	drawText(img, panelX, pad+14, "WIN PROBABILITY", muted)

	odds := append([]demo.OddsView(nil), st.Odds...)
	sort.Slice(odds, func(i, j int) bool { return odds[i].Prob > odds[j].Prob })

	y := pad + 30
	for _, o := range odds {
		p := byID[o.ID]
		col := colorByID[o.ID]
		label := p.Name
		if p.Human {
			label = "you"
		}
		drawText(img, panelX, y+9, label, textCol)
		barRect := image.Rect(panelX, y+14, w-pad, y+24)
		fill(img, barRect, barBg)
		fw := float64(barRect.Dx()) * clamp01(o.Prob)
		bc := col
		if !p.Alive {
			bc = dim(col, 0.35)
		}
		fill(img, image.Rect(barRect.Min.X, barRect.Min.Y, barRect.Min.X+int(fw), barRect.Max.Y), bc)
		drawText(img, panelX, y+36, pct(o.Prob), muted)
		y += 46
	}

	// Footer stat: matches + calibration, proving the odds model is live.
	drawText(img, panelX, h-24, "matches: "+itoa(st.MatchesPlayed), muted)
	if st.OddsSamples > 0 {
		drawText(img, panelX, h-10, "Brier: "+f2(st.Brier), muted)
	}

	if st.MatchOver {
		drawText(img, int(cx)-30, int(cy), "next round", textCol)
	}

	return img
}

// --- tiny drawing helpers (no external graphics deps beyond text) ---

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// fillRoundish just fills a rect (kept as a named helper for readability).
func fillRoundish(img *image.RGBA, r image.Rectangle, c color.RGBA) { fill(img, r, c) }

func fillCircle(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	r2 := r * r
	minX, maxX := int(cx-r), int(cx+r)
	minY, maxY := int(cy-r), int(cy+r)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if dx*dx+dy*dy <= r2 {
				if image.Pt(x, y).In(img.Bounds()) {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}
}

func strokeCircle(img *image.RGBA, cx, cy, r float64, c color.RGBA, thick float64) {
	outer := r * r
	inner := (r - thick) * (r - thick)
	minX, maxX := int(cx-r-1), int(cx+r+1)
	minY, maxY := int(cy-r-1), int(cy+r+1)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			d := dx*dx + dy*dy
			if d <= outer && d >= inner {
				if image.Pt(x, y).In(img.Bounds()) {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}
}

func drawText(img *image.RGBA, x, y int, s string, c color.RGBA) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}

func dim(c color.RGBA, f float64) color.RGBA {
	return color.RGBA{uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), 0xff}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func pct(p float64) string { return itoa(int(math.Round(p*100))) + "%" }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func f2(v float64) string {
	whole := int(v)
	frac := int(math.Round((v - float64(whole)) * 10000))
	fs := itoa(frac)
	for len(fs) < 4 {
		fs = "0" + fs
	}
	return itoa(whole) + "." + fs
}
