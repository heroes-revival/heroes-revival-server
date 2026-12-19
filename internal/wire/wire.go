// Package wire reads the game's requests and writes its responses.
//
// The game talks plain HTTP. Every call is a POST to "/<script>.php" with a
// form body that holds four fields: action, params (a JSON object), token and
// tsec. The answer is always a JSON object with "result_code" and "result".
// See docs/protocol.md for the details.
package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
)

// MaxBodyBytes caps a request body. Real calls are a few kilobytes.
const MaxBodyBytes = 4 << 20

// Request is one call from the game.
type Request struct {
	Host   string // the address the game used to reach this server, like "192.168.0.20:18080"
	Script string // "questAPI", without ".php"
	Action string // "quest_start"
	APIID  int    // the call number the game uses to match the answer; -1 when absent
	UserID int64
	Params map[string]any // the decoded params object (numbers stay json.Number)
	Raw    []byte         // params exactly as received, for logs and tests
	Tick   string         // the game's "tsec" form field: a millisecond counter, new for each call it makes
}

// Name is the readable route of a call, like "questAPI/quest_start".
func (r *Request) Name() string { return r.Script + "/" + r.Action }

// Int reads a whole number from params. ok is false when the key is missing
// or is not a number. The game is strict about types, so we are too.
func (r *Request) Int(key string) (value int64, ok bool) {
	n, isNumber := r.Params[key].(json.Number)
	if !isNumber {
		return 0, false
	}
	v, err := n.Int64()
	return v, err == nil
}

// String reads a text value from params.
func (r *Request) String(key string) (value string, ok bool) {
	value, ok = r.Params[key].(string)
	return value, ok
}

// ErrNotAGameCall means the HTTP request does not look like a game call.
var ErrNotAGameCall = errors.New("not a game call")

// Parse turns an HTTP request into a Request.
func Parse(r *http.Request) (*Request, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("%w: method %s", ErrNotAGameCall, r.Method)
	}
	base := path.Base(r.URL.Path)
	if !strings.HasSuffix(base, ".php") || len(base) <= len(".php") {
		return nil, fmt.Errorf("%w: path %q", ErrNotAGameCall, r.URL.Path)
	}
	r.Body = http.MaxBytesReader(nil, r.Body, MaxBodyBytes)
	if err := r.ParseForm(); err != nil {
		return nil, fmt.Errorf("%w: unreadable form: %v", ErrNotAGameCall, err)
	}
	action := r.PostForm.Get("action")
	if action == "" {
		action = r.URL.Query().Get("action")
	}
	if action == "" {
		return nil, fmt.Errorf("%w: no action", ErrNotAGameCall)
	}
	req := &Request{
		Host:   r.Host,
		Script: strings.TrimSuffix(base, ".php"),
		Action: action,
		APIID:  -1,
		Params: map[string]any{},
		Raw:    []byte(r.PostForm.Get("params")),
		Tick:   r.PostForm.Get("tsec"),
	}
	if len(bytes.TrimSpace(req.Raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(req.Raw))
		dec.UseNumber()
		if err := dec.Decode(&req.Params); err != nil {
			return nil, fmt.Errorf("%w: params is not a JSON object: %v", ErrNotAGameCall, err)
		}
	}
	if id, ok := req.Int("apiID"); ok {
		req.APIID = int(id)
	}
	if id, ok := req.Int("user_id"); ok {
		req.UserID = id
	}
	return req, nil
}

// Response is what a handler answers. Result is encoded as JSON.
type Response struct {
	Code   string         // the game's status string, e.g. "s90001"; some calls expect ""
	Result any            // usually map[string]any; nil becomes {}
	Root   map[string]any // rare extra fields next to "result" (the resource list puts server_time there)
	// ObjectCode sends result_code as an empty object, {}, instead of a
	// string. The home screen call expects it that way.
	ObjectCode bool
	// CodeFields fills that object (the home screen puts the daily login
	// status there).
	CodeFields map[string]any
	// NoCode leaves result_code out. The card growth calls answer that way.
	NoCode bool
	// NoResult leaves result out. Adding a friend answers that way.
	NoResult bool
}

// Body encodes a response as the JSON the game expects.
func (resp Response) Body() ([]byte, error) {
	result := resp.Result
	if result == nil {
		result = map[string]any{}
	}
	var code any = resp.Code
	if resp.ObjectCode {
		obj := map[string]any{}
		for k, v := range resp.CodeFields {
			obj[k] = v
		}
		code = obj
	}
	doc := map[string]any{"result_code": code, "result": result}
	if resp.NoCode {
		delete(doc, "result_code")
	}
	if resp.NoResult {
		delete(doc, "result")
	}
	for k, v := range resp.Root {
		if k == "result_code" || k == "result" {
			return nil, fmt.Errorf("root field %q would overwrite the answer", k)
		}
		doc[k] = v
	}
	return json.Marshal(doc)
}

// Write sends a response to the game.
func Write(w http.ResponseWriter, resp Response) error {
	body, err := resp.Body()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(body)
	return err
}
