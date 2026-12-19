package datafile

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

// invented makes made-up content of n bytes.
func invented(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*37 + 11)
	}
	return b
}

// Known answers for invented content, cross-checked against an independent
// implementation of the format.
var known = []struct {
	name string
	size int
	hex  string
}{
	{"example.dat", 0, ""},
	{"example.dat", 1, "61"},
	{"example.dat", 2, "61c0"},
	{"example.dat", 5, "61c0aa9ecf"},
	{"example.dat", 6, "61c0aa9ecf26"},
	{"example.dat", 7, "6106554f7e893d"},
	{"example.dat", 8, "6106554f7e893d38"},
	{"example.dat", 13, "61c0aa9ecf263d386616be15f8"},
	{"example.dat", 20, "61c0aa9ecf263d386616be15f8b3228dad04b42b"},
	{"example.dat", 41, "61c0aa9ecf263d386616be15f8b3228dad04b42bdf059cf270a29bbc8be12c1a5734fad0e79113abe9"},
	{"example.dat", 100, "61c0aae93f98a71ccc0bf545f17622d8b620d256fd507297c145b95e5c7858435d1ad734cf3231baa73ea309ce91c6daef40a8a91f2d3bfb4612b652deb940135a0e5675f70249c96e627bb883612ad93730f241bca85ed30fd1a1c8eaf143d8af204d4b"},
	{"a", 0, ""},
	{"a", 1, "16"},
	{"a", 2, "1618"},
	{"a", 5, "161855d3e7"},
	{"a", 6, "161855d3e798"},
	{"a", 7, "1660aaf4cf13d3"},
	{"a", 8, "1660aaf4cf13d307"},
	{"a", 13, "161855d3e798d307ccc25f548f"},
	{"a", 20, "161855d3e798d307ccc25f548f7644b1d6104b65"},
	{"a", 41, "161855d3e798d307ccc25f548f7644b1d6104b65bfa04ecb07543797c587c243ae867d437e322675f4"},
	{"a", 100, "1618aa3d7e89f43899b0be8a3e3b221b6d046959df0ae4f2e0159be58bf00ba175a1fa68f91913574fc73a219d19d8adfd808a353ea5b37f8c425b25db73088969e0caeafe01259ce64cf617c185a23b6e0679149751cb3de1a31a19ae3e868df540a9b4"},
	{"settings_EN.dat", 0, ""},
	{"settings_EN.dat", 1, "16"},
	{"settings_EN.dat", 2, "1681"},
	{"settings_EN.dat", 5, "1681aae9f3"},
	{"settings_EN.dat", 6, "1681aae9f331"},
	{"settings_EN.dat", 7, "1660aaf4fc62d3"},
	{"settings_EN.dat", 8, "1660aaf4fc62d370"},
	{"settings_EN.dat", 13, "1681aae9f331d3709961afa88f"},
	{"settings_EN.dat", 20, "1681aae9f331d3709961afa88f6788d86b204b56"},
	{"settings_EN.dat", 41, "1681aae9f331d3709961afa88f6788d86b204b56f75027970745e6cbe20fc234d543be867e23c4ba7a"},
	{"settings_EN.dat", 100, "1681aad3cf894f07ccb0eb511f9d22b1ad02b4b2dfa09c79702a9be5b81e85d0eaa1af0dfc8c1375e9e33a12b3198daddf108a53c7d2b3f79121ad25bd6e04c4d2e0ac5d7f804a9ce6c4de8be00ba2b3cd03bc14792ae53d1e741a91aee3d08d5f08d4b4"},
	{"zz", 0, ""},
	{"zz", 1, "58"},
	{"zz", 2, "5860"},
	{"zz", 5, "5860553df3"},
	{"zz", 6, "5860553df331"},
	{"zz", 7, "5881aad33f134f"},
	{"zz", 8, "5881aad33f134f1c"},
	{"zz", 13, "5860553df3314f1ccc2cafa83e"},
	{"zz", 20, "5860553df3314f1ccc2cafa83ed9441b6b202d95"},
	{"zz", 41, "5860553df3314f1ccc2cafa83ed9441b6b202d95bf0a27971c513779e20f0b0dae68be86f9c826577a"},
	{"zz", 100, "5860aaf47e26d33899c2fa8ae39d886c6d40b4b27f28e42f702a6e972ef0b0d0ea86eb689f8c4c5d4f7ce8849d6463b6f7802ad43e5acefd8c24ad946f7380c4d2832beaef804a729b31f671e00b8aec6e60bc505e51bcf487a36864baf88636d7409ad2"},
}

func TestKnownAnswers(t *testing.T) {
	for _, k := range known {
		plain := append([]byte("PNG"), invented(k.size)...)
		got, err := Encode(plain, k.name)
		if err != nil {
			t.Fatalf("%s/%d: %v", k.name, k.size, err)
		}
		if h := hex.EncodeToString(got[3:]); h != k.hex {
			t.Errorf("%s/%d:\n got %s\nwant %s", k.name, k.size, h, k.hex)
		}
		back, err := Decode(got, k.name)
		if err != nil || !bytes.Equal(back, plain) {
			t.Errorf("%s/%d: decode does not give the original back", k.name, k.size)
		}
	}
}

func TestRoundTripManySizes(t *testing.T) {
	for n := 0; n < 300; n++ {
		plain := append([]byte("PNG"), invented(n)...)
		enc, err := Encode(plain, "tables_EN.dat")
		if err != nil {
			t.Fatal(err)
		}
		dec, _ := Decode(enc, "tables_EN.dat")
		if !bytes.Equal(dec, plain) {
			t.Fatalf("size %d does not round-trip", n)
		}
	}
}

func TestPrefixIsRequiredAndKept(t *testing.T) {
	if _, err := Encode([]byte("ZIPdata"), "x"); !errors.Is(err, ErrNotDataFile) {
		t.Fatalf("got %v", err)
	}
	enc, _ := Encode([]byte("PNGabc"), "x")
	if !bytes.HasPrefix(enc, []byte("PNG")) {
		t.Fatal("prefix was scrambled")
	}
}

func TestNameStopsAtZeroByte(t *testing.T) {
	a, _ := Encode(append([]byte("PNG"), invented(30)...), "name")
	b, _ := Encode(append([]byte("PNG"), invented(30)...), "name\x00ignored")
	if !bytes.Equal(a, b) {
		t.Fatal("bytes after a zero byte changed the result")
	}
}

func TestTheGamesOwnEdgeCaseIsRefused(t *testing.T) {
	// "xxxxxw" selects the last table row; at 19 bytes the game reads past its table.
	if _, err := Encode(append([]byte("PNG"), invented(19)...), "xxxxxw"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if _, err := Encode(append([]byte("PNG"), invented(18)...), "xxxxxw"); err != nil {
		t.Fatalf("a supported size was refused: %v", err)
	}
}

func TestTableShape(t *testing.T) {
	if len(rotations) != 720*6 {
		t.Fatalf("table has %d entries", len(rotations))
	}
	first, last := rotations[:6], rotations[len(rotations)-6:]
	if !bytes.Equal(first, []byte{1, 2, 3, 5, 6, 7}) || !bytes.Equal(last, []byte{7, 6, 5, 3, 2, 1}) {
		t.Fatalf("table order is wrong: %v ... %v", first, last)
	}
}
