// Package qr encodes short texts as QR codes (byte mode, error correction L,
// versions 1–10). It exists so the TOTP enrollment needs no dependency and no
// external service ever sees the secret.
package qr

import "errors"

// Error correction level L, index = version.
var (
	eccPerBlock = [11]int{0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18}
	numBlocks   = [11]int{0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4}
)

type code struct {
	size     int
	dark     [][]bool
	function [][]bool // finder, timing, format …: not masked
}

// Encode returns the modules row by row; true is dark. The quiet zone (four
// modules) is up to the renderer.
func Encode(text string) ([][]bool, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v <= 10; v++ {
		if 4+countBits(v)+8*len(data) <= dataCodewords(v)*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("qr: text too long")
	}
	var bits []bool
	add := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	add(4, 4) // byte mode
	add(len(data), countBits(ver))
	for _, b := range data {
		add(int(b), 8)
	}
	capacity := dataCodewords(ver) * 8
	add(0, min(4, capacity-len(bits)))
	add(0, (8-len(bits)%8)%8)
	for pad := 0xEC; len(bits) < capacity; pad ^= 0xEC ^ 0x11 {
		add(pad, 8)
	}
	words := make([]byte, capacity/8)
	for i, b := range bits {
		if b {
			words[i/8] |= 1 << (7 - i%8)
		}
	}

	best, bestPenalty := (*code)(nil), 0
	for mask := range 8 {
		c := newCode(ver)
		c.drawData(interleave(words, ver))
		c.applyMask(mask)
		c.drawFormat(mask)
		if p := c.penalty(); best == nil || p < bestPenalty {
			best, bestPenalty = c, p
		}
	}
	return best.dark, nil
}

func countBits(ver int) int {
	if ver < 10 {
		return 8
	}
	return 16
}

func rawModules(ver int) int {
	n := (16*ver+128)*ver + 64
	if ver >= 2 {
		a := ver/7 + 2
		n -= (25*a-10)*a - 55
		if ver >= 7 {
			n -= 36
		}
	}
	return n
}

func dataCodewords(ver int) int { return rawModules(ver)/8 - eccPerBlock[ver]*numBlocks[ver] }

// interleave splits data into blocks, appends Reed–Solomon codewords and interleaves both.
func interleave(data []byte, ver int) []byte {
	nb, ecc, raw := numBlocks[ver], eccPerBlock[ver], rawModules(ver)/8
	short, shortLen := nb-raw%nb, raw/nb-ecc
	gen := generator(ecc)
	var blocks, eccs [][]byte
	for i, k := 0, 0; i < nb; i++ {
		n := shortLen
		if i >= short {
			n++
		}
		blocks = append(blocks, data[k:k+n])
		eccs = append(eccs, remainder(data[k:k+n], gen))
		k += n
	}
	out := make([]byte, 0, raw)
	for i := range shortLen + 1 {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := range ecc {
		for _, e := range eccs {
			out = append(out, e[i])
		}
	}
	return out
}

// mul multiplies in GF(2^8) modulo 0x11D.
func mul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z) //nolint:gosec // G115: reduced modulo 0x11D, always below 256
}

func generator(degree int) []byte {
	g := make([]byte, degree)
	g[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range g {
			g[j] = mul(g[j], root)
			if j+1 < degree {
				g[j] ^= g[j+1]
			}
		}
		root = mul(root, 2)
	}
	return g
}

func remainder(data, gen []byte) []byte {
	r := make([]byte, len(gen))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= mul(gen[i], f)
		}
	}
	return r
}

func newCode(ver int) *code {
	c := &code{size: ver*4 + 17}
	for range c.size {
		c.dark = append(c.dark, make([]bool, c.size))
		c.function = append(c.function, make([]bool, c.size))
	}
	for i := range c.size {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	c.finder(3, 3)
	c.finder(c.size-4, 3)
	c.finder(3, c.size-4)
	if ver >= 2 {
		pos := []int{6}
		n := ver/7 + 2
		step := (ver*8 + n*3 + 5) / (n*4 - 4) * 2
		for i := n - 2; i >= 0; i-- {
			pos = append(pos, c.size-7-i*step)
		}
		for i, x := range pos {
			for j, y := range pos {
				if i == 0 && (j == 0 || j == n-1) || i == n-1 && j == 0 {
					continue // finder corners
				}
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						c.set(x+dx, y+dy, max(abs(dx), abs(dy)) != 1)
					}
				}
			}
		}
	}
	if ver >= 7 {
		r := ver
		for range 12 {
			r = r<<1 ^ r>>11*0x1F25
		}
		b := ver<<12 | r
		for i := range 18 {
			x, y := c.size-11+i%3, i/3
			c.set(x, y, b>>i&1 == 1)
			c.set(y, x, b>>i&1 == 1)
		}
	}
	c.drawFormat(0) // reserves the area
	return c
}

func (c *code) set(x, y int, dark bool) { c.dark[y][x], c.function[y][x] = dark, true }

func (c *code) finder(x, y int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			if xx, yy := x+dx, y+dy; xx >= 0 && xx < c.size && yy >= 0 && yy < c.size {
				r := max(abs(dx), abs(dy))
				c.set(xx, yy, r != 2 && r != 4)
			}
		}
	}
}

func (c *code) drawFormat(mask int) {
	data := 1<<3 | mask // level L
	r := data
	for range 10 {
		r = r<<1 ^ r>>9*0x537
	}
	b := (data<<10 | r) ^ 0x5412
	bit := func(i int) bool { return b>>i&1 == 1 }
	for i := range 6 {
		c.set(8, i, bit(i))
	}
	c.set(8, 7, bit(6))
	c.set(8, 8, bit(7))
	c.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		c.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		c.set(c.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, c.size-15+i, bit(i))
	}
	c.set(8, c.size-8, true)
}

func (c *code) drawData(data []byte) {
	i := 0
	for right := c.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for v := range c.size {
			for j := range 2 {
				x, y := right-j, v
				if (right+1)&2 == 0 {
					y = c.size - 1 - v
				}
				if !c.function[y][x] && i < len(data)*8 {
					c.dark[y][x] = data[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (c *code) applyMask(mask int) {
	for y := range c.size {
		for x := range c.size {
			var inv bool
			switch mask {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			case 7:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv && !c.function[y][x] {
				c.dark[y][x] = !c.dark[y][x]
			}
		}
	}
}

// penalty rates how hard a mask is to scan (runs, blocks, balance).
func (c *code) penalty() int {
	p, dark := 0, 0
	for a := range c.size {
		runX, runY := 0, 0
		for b := range c.size {
			runX = c.run(&p, runX, b > 0 && c.dark[a][b] == c.dark[a][b-1])
			runY = c.run(&p, runY, b > 0 && c.dark[b][a] == c.dark[b-1][a])
			if c.dark[a][b] {
				dark++
			}
			if a > 0 && b > 0 && c.dark[a][b] == c.dark[a-1][b] && c.dark[a][b] == c.dark[a][b-1] && c.dark[a][b] == c.dark[a-1][b-1] {
				p += 3
			}
		}
	}
	return p + abs(dark*20-c.size*c.size*10)/(c.size*c.size)*10
}

func (c *code) run(p *int, n int, same bool) int {
	if !same {
		return 1
	}
	n++
	if n == 5 {
		*p += 3
	} else if n > 5 {
		*p++
	}
	return n
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
