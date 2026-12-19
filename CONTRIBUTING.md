# Contributing

Thank you for helping. Here is how to make it easy for everyone.

## Ground rules

- **No game content, ever.** No pictures, sounds, tables, text or code taken from the game, not even small
  pieces in tests. Use invented values. Pull requests that include game content are closed.
- **No money.** No ads, no paid features, no donations tied to this project.
- **Be kind.** Many people here are learning.

## Who looks after this project

The person who started it is not continuing, so nobody may be there to review a pull request. That should
not stop you:

- **Fork it.** The license lets you copy the project, change it and share your version, as long as your
  version stays under the same license with its source code. You do not need permission.
- **Want to take care of it?** Open an issue titled "Maintainer" saying what you would like to do. If
  nobody answers, start from your own fork and say so there, so others can find it.
- **Looking for an active version?** Check the list of forks and the open issues.

## Ways to help

- **Play and report.** If the game freezes or something looks wrong, open an issue with what you did,
  what you expected and the end of `save/server.log`. Lines starting with `UNKNOWN CALL` are especially
  useful.
- **Port a part of the game.** Read the [porting guide](docs/porting-guide.md) and pick something from [pending work](docs/pending.md).
- **Improve the documentation.** If something confused you, it will confuse the next person too.

## Before opening a pull request

```
gofmt -l .        (must print nothing)
go vet ./...
go test ./...
```

Keep each pull request about one thing. Explain what changed, why, and how you checked it.
