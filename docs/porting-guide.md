# Porting guide: adding a part of the game

Each request the game makes is answered by a small function called a *handler*. Adding a part of the
game means writing the handlers for its requests. This guide uses the real example in
`internal/game/tutorial.go`.

## 1. Know the request

Look up the request in [protocol.md](protocol.md): its name (for example `registAPI/regist_name`), its
number (33), the fields the game sends, the status it expects back and the fields it reads from the
answer. If something is not documented, look for `UNKNOWN CALL` lines in a player's log.

## 2. Write the handler

```go
func registName(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	name, ok := req.String("name")
	if !ok || name == "" {
		return wire.Response{}, errors.New("regist_name without a name")
	}
	ctx.Account.Name = name
	return wire.Response{Code: "s110000"}, nil
}
```

Things to know:

- **`ctx.Account` is a copy of the save.** Change it freely. For requests that change progress, the copy
  is written to disk only if your handler returns no error. Never write files yourself.
- **Return an error when the request makes no sense.** Nothing is saved, the game gets a server error,
  and the reason goes to the log.
- **Read fields with the right type.** `req.Int` only accepts numbers and `req.String` only accepts text,
  because the game itself is strict: a number sent as text is read as zero on the phone.
- **Send complete lists.** When the game expects a list such as all your cards, it replaces its own copy
  with what you send. A partial list makes the missing cards disappear on the phone.
- **Use `ctx.Clock.Now()`**, never `time.Now()`, so tests can control time.
- **Use `ctx.Config`** for any number a player might want to change, and add it to the settings.

## 3. Register it

```go
func init() {
	Register(Call{Script: "registAPI", Action: "regist_name", APIID: 33, Handler: registName, ChangesSave: true})
}
```

Set `ChangesSave: true` for any request that changes progress. The server then also protects it against
the game sending the same request twice.

## 4. Test it

Add a test that sends the request the way the game does and checks both the answer and the save. See
`internal/httpserver/httpserver_test.go` for ready-made helpers. Use invented values only: never put
real game data in tests or in this repository.

```
go test ./...
```

## 5. Share it

The original project is closed to pull requests, so publish the change in your own fork. Say what the request does,
how you checked it, and anything you are unsure about. If you tested it on a real phone, say what you saw.
