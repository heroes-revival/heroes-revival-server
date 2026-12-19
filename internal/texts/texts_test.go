package texts

import "testing"

func TestReplace(t *testing.T) {
	file := []byte("\x05\x00Hello\x00\x00\x0a\x00Wait %d%%..")
	got, _, err := Replace(file, map[string]string{"Wait %d%%..": "x"})
	if err == nil {
		t.Fatalf("a wrong length must not be read as a text: %q", got)
	}
	file = []byte("\x05\x00Hello\x00\x00\x09\x00Wait %d%%")
	got, missing, err := Replace(file, map[string]string{"Wait %d%%": "Please wait", "Hello": ""})
	if err != nil || len(missing) != 0 || string(got) != "\x00\x00\x00\x00\x0b\x00Please wait" {
		t.Fatalf("%q %v", got, err)
	}
	if _, missing, err := Replace(file, map[string]string{"Bye": "x"}); err != nil || len(missing) != 1 {
		t.Fatal("a text that is not there must be reported")
	}
}

func TestCheck(t *testing.T) {
	for _, ok := range [][2]string{{"a %d of %s", "b %d"}, {"a %d%%", "b"}, {"a", "b"}, {"%d%%", "%d%% done"}} {
		if err := Check(ok[0], ok[1]); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range [][2]string{{"a", "b %s"}, {"a %d", "b %s"}, {"a %d of %s", "b %s of %d"}, {"a %d", "100%"}, {"a 1%%", "100%"}} {
		if Check(bad[0], bad[1]) == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}
