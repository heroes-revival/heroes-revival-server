# How it works

## The short version

The game on your phone was built to ask a company server for everything: your cards, your coins, the
result of each battle, the pictures to download. That server is gone. This program answers those
questions instead, from your computer.

```
  Phone                                   Your computer
  ┌──────────────┐   "I won this battle"  ┌──────────────────────┐
  │  the game    │ ─────────────────────► │  play                │
  │  (patched to │                        │   - checks the rules │
  │  ask your    │ ◄───────────────────── │   - updates the save │
  │  computer)   │   "here are your       │   - answers          │
  └──────────────┘    rewards"            └──────────────────────┘
```

The game does most of the work itself: the graphics, the battles you watch, the menus. The server decides
the things a server should decide: what you own, what you earn and what the shop sells.

In the app that needs no computer, the same program runs inside the phone, next to the game:
[without-a-computer.md](without-a-computer.md).

## A request, step by step

1. The game sends a request like "start quest 4 with team 1". Each kind of request has a name, such as
   `questAPI/quest_start`, and a number the game uses to match the answer.
2. `play` finds the rule written for that request (in `internal/game`).
3. The rule works on a copy of your save. If everything is fine, the new save is written to disk
   **before** the answer leaves, so a crash can never lose progress the game already showed you.
4. The answer goes back to the game, which shows the result.

If the game repeats a request, for example after losing the Wi-Fi for a moment, the server recognizes it
and sends the same answer again instead of giving the reward twice.

If the game asks for something the server does not know yet, the server writes it to the log
(`save/server.log`, lines starting with `UNKNOWN CALL`) and, by default, answers with an empty "OK" so the
game can try to carry on. These lines show what is still missing.

## Downloads

When the game starts it also downloads pictures and a data bundle. The server takes them from your
`game-files` folder, which you prepare from your own copy of the game. See [game-files.md](game-files.md).

## Where things live in the code

| Folder | What it does |
|---|---|
| `cmd/play` | The program you run: reads settings, opens the save, starts the server. |
| `internal/wire` | Reads the game's requests and writes its answers. |
| `internal/game` | The game rules. One file per part of the game. |
| `internal/save` | Your save on disk: safe writing, backups, export and import. |
| `internal/config` | The settings file and its checks. |
| `internal/clock` | The server's idea of "now" and of "today". |
| `internal/gamefs` | Opens the game files, from the folder or from inside the app. |
| `internal/assets` | Hands out the downloaded files. |
| `internal/datafile` | Reads and writes the scrambled format the game requires for its data files. |
| `internal/httpserver` | Connects the network to the rules and writes the log. |
