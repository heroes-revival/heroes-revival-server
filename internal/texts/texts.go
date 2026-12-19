// Package texts changes lines in the game's text file: a list of texts, each
// one preceded by its length (2 bytes, little endian).
package texts

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Replace changes every text equal to a key of changes into its value.
// It also returns the keys the file does not have, in order.
func Replace(data []byte, changes map[string]string) (changed []byte, missing []string, err error) {
	var out []byte
	found := map[string]bool{}
	for len(data) > 0 {
		if len(data) < 2 {
			return nil, nil, errors.New("the text file is cut short")
		}
		n := int(binary.LittleEndian.Uint16(data))
		if len(data) < 2+n {
			return nil, nil, errors.New("the text file is cut short")
		}
		text := string(data[2 : 2+n])
		data = data[2+n:]
		if to, ok := changes[text]; ok {
			if err := Check(text, to); err != nil {
				return nil, nil, err
			}
			found[text] = true
			text = to
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(len(text)))
		out = append(out, text...)
	}
	for text := range changes {
		if !found[text] {
			missing = append(missing, text)
		}
	}
	slices.Sort(missing)
	return out, missing, nil
}

var blank = regexp.MustCompile(`%[-+ #0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

// Check refuses a text that would ask the game for values it does not give:
// its blanks (%d, %s) must be the first blanks of the old text, in order.
func Check(from, to string) error {
	list := func(s string) []string {
		return slices.DeleteFunc(blank.FindAllString(s, -1), func(b string) bool { return b == "%%" })
	}
	old, now := list(from), list(to)
	if len(now) > len(old) || !slices.Equal(now, old[:len(now)]) || strings.Contains(from, "%") && strings.Contains(blank.ReplaceAllString(to, ""), "%") {
		return fmt.Errorf("%q does not fit in the place of %q: keep its %% parts, in the same order, or drop the last ones", to, from)
	}
	if len(to) > 0xffff {
		return errors.New("text too long")
	}
	return nil
}
