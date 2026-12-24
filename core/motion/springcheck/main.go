// Command springcheck moves a grid of springs with core/motion, every
// frequency and damping a design can give in small steps, across several
// distances, and writes each frame's position, drawn cells and whether it
// came to rest, as binary, to standard output: 8, 4 and 1 bytes, little
// endian.
// web/scripts/springs-native.mjs runs it natively and as WebAssembly under
// Node and compares the two: the bits of the numbers may differ (a native
// build fuses multiplies and adds, and computes math.Exp with other
// instructions), the cells and the rests must not.
package main

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"

	"github.com/adzpm/parfait/core/motion"
)

// The grid: what core.MinFrequency to MaxFrequency and MinDamping to
// MaxDamping allow, in steps.
const (
	minFrequency, maxFrequency, frequencyStep = 2.0, 50.0, 0.75
	minDamping, maxDamping, dampingStep       = 0.2, 2.0, 0.05
	frames                                    = 240
)

var moves = [][2]float64{{0, 24}, {-1000, 1000}, {37, -5}, {3, 0}}

func main() {
	w := bufio.NewWriterSize(os.Stdout, 1<<20)
	defer func() {
		if err := w.Flush(); err != nil {
			os.Exit(1)
		}
	}()
	var buf [13]byte
	for f := minFrequency; f <= maxFrequency+1e-9; f += frequencyStep {
		for z := minDamping; z <= maxDamping+1e-9; z += dampingStep {
			for _, mv := range moves {
				m := motion.New(mv[1], f, z)
				m.Appear(mv[0])
				for range frames {
					rested := m.Step()
					pos, _ := m.State()
					binary.LittleEndian.PutUint64(buf[0:], math.Float64bits(pos))
					binary.LittleEndian.PutUint32(buf[8:], uint32(int32(m.Cells())))
					buf[12] = 0
					if rested {
						buf[12] = 1
					}
					_, _ = w.Write(buf[:])
				}
			}
		}
	}
}
