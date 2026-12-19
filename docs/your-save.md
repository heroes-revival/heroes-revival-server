# Your save

Your progress lives in the `save` folder next to `play`:

| File | What it is |
|---|---|
| `account.json` | Your progress: name, level, currencies, cards and so on. Plain text you can open. |
| `backups/` | A copy of your save from before each of your last 10 starts of `play` or changes in the account editor, together. |
| `server.log` | What happened during play. Look here first when something goes wrong. |

## It saves by itself

There is no save button. Every time the game reports something that changes your progress, the server
writes the new save to disk and only then answers the game.

The writing is done in a careful way: the new save goes to a temporary file first, and only when it is
completely on disk does it replace the old one. If your computer crashes or loses power in the middle,
you keep the previous save, never a broken mix of both.

## If something goes wrong

When `play` starts and finds that `account.json` is damaged, it:

1. keeps the damaged file, renamed to `account.json.damaged-<date>`, so nothing is thrown away;
2. restores the newest backup that is in good shape;
3. tells you about it in the window.

You can also restore a backup by hand: stop `play`, then run
`play import save/backups/<the backup you want>.json`.

## Moving to another computer

```
play export my-save.json        on the old computer
play import my-save.json        on the new one
```

`play` must be stopped for both. Import checks the whole file before changing anything and keeps your
current save as a backup first.

The trainer page has the same two actions, under "Move your progress"; there `play` stays open and the game must be closed.

## Taking your progress to the app without a computer

The app made by `patch offline` keeps its own save on the phone. To start it with the progress you have on the
computer:

```
play export my-save.json                                    (with play closed)
patch offline heroes-game-files.zip my-save.json            (with the patcher)
```

Then install the new app. The first time it opens it loads this save in place of the progress on the phone, and
only once. Use the same patcher folder as before, with its `key`, so that the new app installs over the old one.

There is no tested way yet to bring progress from that app back to the computer.

## Changing your account

The account editor (`http://127.0.0.1:18080/editor/`, with `play` open) is the easy way: it checks every
value and keeps a backup. See [trainer.md](trainer.md).

## Editing your save by hand

You can. The file has a `checksum` line that is used to notice damage; if you change anything else, the
checksum no longer matches and the file is treated as damaged. So:

1. stop `play`;
2. make a copy of `account.json`, just in case;
3. delete the line that starts with `"checksum"` and change what you want;
4. start `play`. It accepts the file and writes a fresh checksum.

## Saves from older versions

Every save records the version of its format. A newer `play` upgrades older saves automatically the
first time it opens them. An older `play` refuses saves made by a newer one, instead of damaging them.
