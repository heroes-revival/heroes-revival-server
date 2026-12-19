# Contributing

## Changing the project

The person who started it is not continuing it, so issues and pull requests are closed and there is no support.
That should not stop you:

- **Fork it.** The license lets you copy the project, change it and share your version, as long as your
  version stays under the same license with its source code. You do not need permission.
- **Looking for an active version?** Check the list of forks.

## If you continue it

- **No game content, ever.** No pictures, sounds, tables, text or code taken from the game, not even small
  pieces in tests. Use invented values.
- **No money.** No ads, no paid features, no donations tied to the project.
- **Where to start.** Read the [porting guide](docs/porting-guide.md) and pick something from
  [pending work](docs/pending.md). Lines starting with `UNKNOWN CALL` in `save/server.log` show what the game
  asked for and the server does not know yet.

Before sharing a change:

```
gofmt -l .        (must print nothing)
go vet ./...
go test ./...
```
