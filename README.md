# Heroes Revival — Server

The official servers of the mobile card game *Heroes* were shut down years ago. Without them the game
cannot get past its loading screen. This project is a small program that plays the part of those servers
on your own computer, so the game can be played again.

It is a fan preservation project. It is free, it will always be free, and it is not connected to the
original game's makers in any way.

> **Status: playable**, from a new game onwards: on 64-bit phones, on phones that run 32-bit apps and on the
> LDPlayer 9 emulator. Some parts were only checked by automatic tests so far.
>
> **Just want to play?** The **[patcher](https://github.com/heroes-revival/heroes-revival-patcher#play-without-a-computer)** makes an app with this server already inside:
> no computer, no internet. Follow its [step by step guide](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/player-guide.md). The rest of this page is for playing with the server on a computer, to change its
> settings, use the trainer or work on it.
>
> **Finished, not maintained.** There is no support, and issues and pull requests are closed. You are free to copy
> the project ("fork"), change it and share your version. See [CONTRIBUTING.md](CONTRIBUTING.md).

## The projects

| Project | What it is | For whom |
|---|---|---|
| [heroes-revival-patcher](https://github.com/heroes-revival/heroes-revival-patcher) | **Start here to play.** Turns your copy of the game into an app that works again | Players |
| **heroes-revival-server** (this one) | Plays the part of the old servers. Already inside the apps the patcher makes; run it on a computer to change settings, use the trainer or develop | Curious players, developers |
| [heroes-revival-app64](https://github.com/heroes-revival/heroes-revival-app64) | The translator that lets the 32-bit game run on 64-bit phones. Already inside the patcher | Developers |
| [Documentation index](docs/README.md) | How the game, its server and their requests work | Curious players, developers |

None of them includes the game or its files.

## What works today

| | |
|---|---|
| ✅ Works | New game, tutorial, story battles, eggs, shop, gifts, daily login, prize wheel, arena, friends |
| ✅ Works | **Playing without a computer**, also on phones that run only 64-bit apps, with the app made by the patcher |
| ✅ Works | With the server on a computer: LDPlayer 9 and 32-bit capable phones |
| ✅ Works | [Trainer](docs/trainer.md): any card, item, level or currency, from a page in your browser |
| 🟡 In place, not yet confirmed in the game | Evolution, fusion, limit break, training, tower, events, missions, auto battle |
| ❌ Missing | Runes, some smaller parts, several players on one server |
| ❌ Not possible today | iPhone |
| ❌ Not included | The game files. Without them the game does not start |

The full list, with the exact emulator settings that worked: **[docs/status.md](docs/status.md)**.

## What you need

- A computer running Windows, macOS or Linux. Nothing else to install.
- Your own copy of the game for Android, and the game files prepared from it. This project does not
  include or share any game files. See [docs/game-files.md](docs/game-files.md).
- This program: get `play` for your system from [Releases](https://github.com/heroes-revival/heroes-revival-server/releases), or build it yourself.
- The separate **[patcher](https://github.com/heroes-revival/heroes-revival-patcher/releases)** (`patch`, with its `rules` folder) next to `play`. It adapts your copy
  of the game to talk to your computer instead of the old servers.
- A phone or emulator with Android 7 or newer **that runs 32-bit apps** ([how to check yours](docs/status.md#phones-that-run-only-64-bit-apps)),
  or [LDPlayer 9 with these settings](docs/status.md#ldplayer-settings-that-worked). Phones that run only 64-bit apps
  need the app with the server inside instead.

## Where everything goes

Make a folder for the game on your computer and put these in it, side by side:

```
my-folder/
├─ play.exe            this program (play on macOS and Linux)
├─ patch.exe           the patcher (patch on macOS and Linux)
├─ rules/              comes with the patcher
│  └─ known-builds.json
└─ game-files/         your game files, with exactly this name
   ├─ index.json       <- must be here, not one folder deeper
   ├─ client/          the original Android app
   ├─ download/        pictures and other files the game downloads
   └─ tables/          the game's tables
```

If your game files are in a zip, extract it inside this folder. The common mistake is ending up with
`game-files/game-files/`: move the inner one up. Then open a terminal in the folder ([how](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/player-guide.md#3-open-a-terminal-in-the-folder)) and run
`play check` (`.\play check` in PowerShell, `./play check` on macOS and Linux). It says `Game files are complete`, or lists what is missing.

**This project does not include the game files, does not distribute them and cannot tell you where to
get them** ([why, and what could change](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/get-the-game-files.md)). They belong to the game's rights holders. [docs/game-files.md](docs/game-files.md) describes
what the folder holds.

To keep the files somewhere else, set `folders.game_files` in `config.jsonc`.

## Playing

1. Double-click `play` (`play.exe` on Windows).
   A window opens and shows something like:

   ```
   Heroes Revival server is running.
     On this computer:  http://127.0.0.1:18080
     On your network:   http://192.168.0.20:18080   <- use this address when patching the game
   ```

2. The first time, `play` uses the patcher to make `app/heroes-revival.apk`, the game set to talk to
   this computer (the line "Game app" says so). Uninstall the original game from your phone, then install
   that file. It is made again only if the computer's address or the patcher changes; then install the new
   file over the old one, without uninstalling, and nothing on the phone is lost. Android blocks apps from outside the
   store at first: [how to allow it](https://github.com/heroes-revival/heroes-revival-patcher#installing-on-the-phone). If the computer has several
   network addresses, choose one in `app.address` in `config.jsonc`.
3. With the window open, start the game on your phone (connected to the same Wi-Fi) and play.
   On LDPlayer, drag the `.apk` file onto the emulator window to install it.
4. To stop, close the window or press Ctrl+C. Your progress is saved after every action, so there is
   nothing to save by hand.

The first start creates these next to `play`:

| Name | What it is |
|---|---|
| `config.jsonc` | Your settings, with a note next to each one. See [docs/configuration.md](docs/configuration.md). |
| `save/` | Your progress, its automatic backups and a log. See [docs/your-save.md](docs/your-save.md). |
| `app/` | The game app made for your phone, and the address it talks to. |
| `key/` | Your signing key, made once by the patcher. Keep it and do not share it: an updated app must be signed with the same key. |

Other commands, for a terminal:

```
play check               check config.jsonc and the game files without starting
play catalog my-lists    write cards.csv and items.csv: the numbers the settings use
play export my-save.json copy your save to a file (to move it to another computer)
play import my-save.json replace your save with that file (your current save is backed up first)
```

## Trainer: change your account

Want to start strong, or just try everything? With `play` open, go to <http://127.0.0.1:18080/editor/> in
the browser of the same computer:

- add **any card**, at any level, in as many copies as you want;
- set your **level, Bits, premium currency, friend points and items**;
- change your name, fill the energy, enlarge the box.

Finish the tutorial first, and close the game before saving a change. Every change keeps a backup. Step by
step and limits: **[docs/trainer.md](docs/trainer.md)**. You can then
[take that account to the app that needs no computer](docs/your-save.md#taking-your-progress-to-the-app-without-a-computer).

## If something does not work

| What you see | What to do |
|---|---|
| Android refuses to install the app ("not installed", "not compatible") | First [allow apps from outside the store](https://github.com/heroes-revival/heroes-revival-patcher#installing-on-the-phone). If the phone runs only 64-bit apps ([check it](docs/status.md#phones-that-run-only-64-bit-apps)), use the 64-bit app. Otherwise uninstall the original first |
| The game never gets past the first screen or shows a connection error | Is `play` open? Same Wi-Fi? If the computer's firewall asks, allow `play` on private networks. If the computer's address changed, start `play` again and install the new app over the old one |
| `play` says the game files are not in place | Run `play check`. Usually it is `game-files/game-files/` |
| Black areas or missing texts on an emulator | Use the app made by the patcher, and the [settings that worked](docs/status.md#ldplayer-settings-that-worked) |
| Windows warns about an unknown program | The programs are not signed by a company. Compare them with `SHA256SUMS.txt` in the release, or build them yourself |
| Anything else | Look at the end of `save/server.log`: it says what the game asked for and what went wrong |

## Building it yourself

Install [Go](https://go.dev/dl/) 1.23 or newer, then:

```
go test ./...
go build -o play ./cmd/play        (on Windows: -o play.exe)
```

The result is a single file with no other requirements.

## Learn more

**[Documentation index](docs/README.md)**: every page, by subject. The most used:

- [What works and what does not](docs/status.md), with the emulator settings.
- [Trainer](docs/trainer.md): cards, items, levels and currencies.
- [Settings](docs/configuration.md): everything `config.jsonc` can change.
- [How it works](docs/how-it-works.md): a plain picture of what happens when you play.
- [Why Go](docs/why-go.md): why this server is written the way it is.
- [Pending work](docs/pending.md): what is missing and where to start. Begin here to continue the project.
- [Porting guide](docs/porting-guide.md): how to add a part of the game, with a full example.
- [Playing without a computer](docs/without-a-computer.md): how the server runs inside the app.
- [Changing the project](CONTRIBUTING.md)

## Legal and copyright

- **Unofficial fan project, with no commercial purpose.** It is not affiliated with, authorized, endorsed or sponsored by
  the original game's developers, publisher or rights holders.
- **The game is not here.** This repository has no code, pictures, sounds or data taken from it, and the program never downloads them. Each player supplies their own copy. The game, its characters, names, pictures, music and texts belong to their
  respective owners. All trademarks belong to their owners and, where they appear, only say what the software works with.
- **The license below covers only this project's own code.** It gives no rights over the game. Please do not share the
  game, its files or an app that has the game inside, and follow the laws of your country.
- **No warranty.** The software is provided as it is; you use it at your own risk.

## License

GNU General Public License, version 3 or later (see [LICENSE](LICENSE)). In plain words: anyone may use,
study, change and share this code, and anyone who shares a changed version must share its source code
under the same license. That keeps the project open for good.
