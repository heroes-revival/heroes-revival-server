// Package datafile reads and writes the scrambled format the game uses for
// its data files, such as the bundle of game tables it downloads at start.
//
// The game only accepts these files in this exact format, so the server must
// produce it. It is not encryption with a secret: a file starts with the
// three letters "PNG", and every byte after them is bit-rotated by an amount
// taken from a fixed table. Which row of the table is used depends on the sum
// of the letters of the file's name. That is all there is to it.
package datafile

import (
	"bytes"
	"errors"
	"fmt"
)

// Prefix starts every file in this format. It is never scrambled.
var Prefix = []byte("PNG")

// ErrNotDataFile means the data does not start with Prefix.
var ErrNotDataFile = errors.New(`not a game data file (it does not start with "PNG")`)

// ErrUnsupported is returned for the one combination of name and size the
// game itself cannot handle reliably: it reads past the end of its own table.
// Pick another file name or size.
var ErrUnsupported = errors.New("this file name and size combination is not supported by the game")

// rotations is the game's table: every ordering of 1, 2, 3, 5, 6 and 7, in
// dictionary order (720 rows of 6), stored as one flat list.
var rotations = func() []byte {
	row := []byte{1, 2, 3, 5, 6, 7}
	flat := make([]byte, 0, 720*6)
	for {
		flat = append(flat, row...)
		if !nextPermutation(row) {
			return flat
		}
	}
}()

func nextPermutation(p []byte) bool {
	i := len(p) - 2
	for i >= 0 && p[i] >= p[i+1] {
		i--
	}
	if i < 0 {
		return false
	}
	j := len(p) - 1
	for p[j] <= p[i] {
		j--
	}
	p[i], p[j] = p[j], p[i]
	for a, b := i+1, len(p)-1; a < b; a, b = a+1, b-1 {
		p[a], p[b] = p[b], p[a]
	}
	return true
}

// row picks the table row for a file name: the sum of its bytes (up to the
// first zero byte), wrapping at 32 bits, modulo the number of rows.
func row(name string) int {
	var sum uint32
	for i := 0; i < len(name) && name[i] != 0; i++ {
		sum += uint32(name[i])
	}
	return int(sum % 720)
}

// amounts returns how far each byte is rotated. The bytes are taken in
// blocks whose width grows from (length mod 7) up to 7 and back down; a
// width-7 block reads one column past its row, into the next one, exactly
// as the game does.
func amounts(name string, n int) ([]byte, error) {
	base := row(name) * 6
	out := make([]byte, 0, n)
	initial := n % 7
	if initial < 2 {
		initial = 1
	}
	width, step := initial, 1
	if initial == 6 {
		step = -1
	}
	for len(out) < n {
		for col := 0; col < width && len(out) < n; col++ {
			at := base + col
			if at >= len(rotations) {
				return nil, ErrUnsupported
			}
			out = append(out, rotations[at])
		}
		if initial != 6 {
			width += step
			if width == 7 || width == initial {
				step = -step
			}
		}
	}
	return out, nil
}

// Encode scrambles plain, which must start with Prefix, for a file called name.
func Encode(plain []byte, name string) ([]byte, error) {
	return transform(plain, name, rotl)
}

// Decode unscrambles data read from a file called name. The result still
// starts with Prefix.
func Decode(data []byte, name string) ([]byte, error) {
	return transform(data, name, rotr)
}

func transform(data []byte, name string, rotate func(b, n byte) byte) ([]byte, error) {
	if !bytes.HasPrefix(data, Prefix) {
		return nil, ErrNotDataFile
	}
	body := data[len(Prefix):]
	shift, err := amounts(name, len(body))
	if err != nil {
		return nil, fmt.Errorf("%s (%d bytes): %w", name, len(body), err)
	}
	out := make([]byte, len(data))
	copy(out, Prefix)
	for i, b := range body {
		out[len(Prefix)+i] = rotate(b, shift[i])
	}
	return out, nil
}

func rotl(b, n byte) byte { n &= 7; return b<<n | b>>(8-n) }
func rotr(b, n byte) byte { n &= 7; return b>>n | b<<(8-n) }
