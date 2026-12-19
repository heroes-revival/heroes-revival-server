# Playing without a computer

The patcher can make an app with this server and your game files inside. To make and install one, see the
[patcher's README](https://github.com/heroes-revival/heroes-revival-patcher#play-without-a-computer). This page explains how it works, for whoever changes it.

## The idea

The game does not know where its server is; it only asks an address. In this app the address is the phone
itself (`127.0.0.1`, port 18080), and the server starts and stops with the game. It is the same `play` program as on the
computer, built for Android.

| | 32-bit app | 64-bit app |
|---|---|---|
| What it is | The player's game with a few files added | A new app that carries the player's game and runs it through a translator |
| Who starts the server | The small library the patcher adds to the game | The app |
| Server program | 32-bit ARM, or PC for emulators | 64-bit ARM |
| Installed as | The original game (takes its place) | `heroes.revival` (beside it) |

## How the server knows

Three environment variables, set by whoever starts it:

| Variable | Meaning |
|---|---|
| `REVIVAL_HOME` | Folder for the settings, the save and the log, in the app's own storage |
| `REVIVAL_DATA` | The installed app. The game files are read from `assets/heroes-data.zip` inside it, without extracting them (`internal/gamefs`) |
| `REVIVAL_APP` | The game's own app, for its pictures and tables |

`TZ` gives the phone's time zone, so the day changes at the right time.

If that archive has a `save-to-load.json`, the server loads it once in place of the current save
(`cmd/play/packed.go`).

## Known limits

- Updates keep the progress only when the new app is signed with the same key.
- Uninstalling or clearing the app's data deletes the progress.
- `config.jsonc` is inside the app's storage and cannot be edited there. To play with other settings, use the server on a
  computer.
- Android keeps raising the minimum version an app must be made for. The 32-bit app is exactly at the limit of
  Android 15; the 64-bit one is made for Android 13.
