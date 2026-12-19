package wire

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func post(target, body string) *Request {
	r := httptest.NewRequest("POST", target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err := Parse(r)
	if err != nil {
		panic(err)
	}
	return req
}

func TestParseReadsTheEnvelope(t *testing.T) {
	form := url.Values{"action": {"quest_start"}, "params": {`{"apiID":39,"user_id":123456789,"quest_id":4,"lang":"1"}`}}
	req := post("/questAPI.php?action=quest_start", form.Encode())
	if req.Name() != "questAPI/quest_start" || req.APIID != 39 || req.UserID != 123456789 {
		t.Fatalf("envelope misread: %+v", req)
	}
	if v, ok := req.Int("quest_id"); !ok || v != 4 {
		t.Fatal("number not read")
	}
	if _, ok := req.Int("lang"); ok {
		t.Fatal("a quoted number must not be read as a number (the game is strict about types)")
	}
	if v, ok := req.String("lang"); !ok || v != "1" {
		t.Fatal("text not read")
	}
}

func TestActionMayComeOnlyFromTheURL(t *testing.T) {
	req := post("/pingAPI.php?action=ping", url.Values{"params": {`{}`}}.Encode())
	if req.Action != "ping" || req.APIID != -1 {
		t.Fatalf("got %+v", req)
	}
}

func TestNotGameCalls(t *testing.T) {
	cases := []struct{ method, target, body string }{
		{"GET", "/homeAPI.php?action=login", ""},
		{"POST", "/collect", "action=x"},
		{"POST", "/homeAPI.php", "params={}"},
		{"POST", "/homeAPI.php?action=login", "params=[1,2"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.target, strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if _, err := Parse(r); !errors.Is(err, ErrNotAGameCall) {
			t.Errorf("%s %s: expected ErrNotAGameCall, got %v", c.method, c.target, err)
		}
	}
}
