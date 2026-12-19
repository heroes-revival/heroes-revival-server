# What works and what does not

As of version 1.2.0. "Played" means a person did it in the real game with this server. "Automatic tests
only" means the code is there and its tests pass, but nobody has confirmed it in the game yet: it may
work perfectly or show a problem. Reports of either are welcome.

## Where the game runs

| Where | Result |
|---|---|
| LDPlayer 9 (Android emulator for Windows) | **Works.** Settings below |
| Phone that runs 32-bit apps, server on the computer | **Works.** Tried on a Xiaomi Mi 9T Pro, Android 11 |
| Phone that runs only 64-bit apps, server inside the app | **Works.** Tried on a POCO X7 Pro only: battles, sound and video, at 60 pictures a second most of the time |
| 32-bit app with the server inside | **Works on LDPlayer 9:** login and battles. Not tried on a phone yet |
| Other emulators | Not tried |
| iPhone and iPad | Not supported |

The server itself was used on Windows 11. The macOS and Linux programs are built and the tests pass on
those systems, but nobody has played with them yet.

### LDPlayer settings that worked

| Setting | Value |
|---|---|
| Version | LDPlayer 9, build 9.5.31 |
| Android | 9, 64-bit instance (it also runs 32-bit apps) |
| Resolution | 720 x 1280, portrait ("Mobile"), 320 DPI |
| CPU | 4 cores |
| Memory | 4096 MB |
| Frames per second | 60, vertical sync off |
| Root | On in our test. Nothing here uses it, but we did not try with it off |

Other values may work too; these are only the ones tried. Use the app made by the patcher: the original
app shows black areas and missing texts on this emulator, and the patcher corrects them.

### Phones that run only 64-bit apps

The game was only ever released as a 32-bit app, and phones whose processor or Android dropped those refuse it: "app
not installed", "not compatible" or `INSTALL_FAILED_NO_MATCHING_ABIS`. For them the patcher makes a different app,
`heroes-revival-64bit.apk`, which runs your copy of the game through a translator
([heroes-revival-app64](https://github.com/heroes-revival/heroes-revival-app64)). It always has the server inside.

To check a phone connected with a cable and USB debugging on:

```
adb shell getprop ro.product.cpu.abilist32
```

An answer such as `armeabi-v7a,armeabi` means it runs 32-bit apps. An empty answer means it needs the 64-bit app.

Known about the 64-bit app: it was tried on one phone model, a long session was not measured, and once during
development the game closed while loading, with a cause not found yet.

## The game, part by part

| Part | State |
|---|---|
| First start, downloads, login | Played |
| New game: tutorial, first team, free egg, map | Played |
| Story battles and their rewards | Played |
| Eggs, item shop, gift box, daily login | Played |
| Prize wheel | Played |
| Arena fights, fights against a friend or the own team, giving up a friendly fight | Played |
| Story scenes of the events | Played. Eight of the fifteen are in Japanese in the original app, unless your game files have a translation. They need an app made by patcher 1.2 or newer, or they are cut off or show loose strips on long screens |
| Helpers and friends (made by the server) | Played |
| Choosing a name | Played |
| Account editor (trainer) | Played |
| Giving up or losing a story battle, continue capsules | Automatic tests only |
| Selling, fusion, evolution, limit break | Automatic tests only |
| Training zone | Automatic tests only |
| Tower | Automatic tests only |
| Events, Daily island, auto battle | Automatic tests only |
| Collecting missions, weekly arena prizes | Automatic tests only |
| Runes | **Missing** |
| Social network friends, flash and race events, arena leagues, daily leaderboard | **Missing** |
| Limit breaks that need other materials | **Missing** |
| Real money and VIP shop | Left out on purpose |
| Playing together on one server | **Missing:** one server holds one player |
| Playing without a computer | Played, with the app made by `patch offline` |
| Taking a save from the computer to that app | Played (64-bit app) |

**Blue shapes instead of a creature in battle** mean that its battle picture is not in the game files: the original ones
of many cards were never preserved. Put a picture of your own, or a copy of another one, in `download/` under the name
`enemy_NNNN.png` (256 x 256, see [game-files.md](game-files.md)).

Details and where to start on each missing part: [pending.md](pending.md).
