# Game files

The game downloads pictures, sounds and a data bundle from its server when it starts. Some of the
server's own rules also need tables from the game (card stats, quests, enemies). All of that belongs to
the game's rights holders, so **this project does not include it, share it or say where to get it**
([why, and what could change](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/get-the-game-files.md)).

Each player supplies them from their own copy of the game. The folder is called `game-files` and sits
next to `play`, so that `game-files/index.json` exists (the README has a picture of it). `play check`
compares every file with the fingerprints in `index.json` and lists what is missing or damaged.

The folder looks like this:

| Item | What it is |
|---|---|
| `download/` | Every file the game downloads, under the exact name it asks for. Identical files are stored once. |
| `client/` | The original Android app, used by the patcher. |
| `client/scenes/` | Optional. Other versions of the story scenes (`pro_NNNN.zip`), for example translated. The patcher uses them instead of the app's. |
| `client/assets/` | Optional. Your own versions of other files of the app's `assets`, under the same names, for example the title screen. The patcher uses them instead of the app's. |
| `tables/` | The game tables the server's rules read. |
| `tables/override/` | Optional. A table here (for example `card.tbl`) replaces the original table of the same name, for the server and for the game, which downloads it. This is how added cards, evolution recipes or items reach the game. Only names the game already has are accepted. |
| `pending/` | Optional. Files of parts the server does not handle yet, with notes, kept for contributors (see [pending.md](pending.md)). The server never reads it. |
| `index.json` | One entry per file: size, fingerprints, kind and where it came from, plus the extra names that point to an identical file. |
| `catalog.csv` | The same list, one row per name the game can ask for, to browse in a spreadsheet. |

The `game-files` folder is listed in `.gitignore`, so it can never be committed by accident.

Without the folder the server still starts, but the game cannot get past its loading screen.

> There is no tool here that builds this folder from a copy of the game. It would be a welcome
> contribution: it must work only on files the person already has, and never download any.

The fingerprints only tell whether a file is the expected one. They do not give anyone the right to
share those files.
