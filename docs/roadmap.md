# Roadmap

Where the project stands and what comes next. Each step ends with something that can be tried.
What was confirmed in the real game, and what only by automatic tests: [status.md](status.md).

| Step | What | Status |
|---|---|---|
| 1 | Foundation: requests and answers, safe save with backups, export and import, checked settings, the `play` program | Done |
| 2 | A new game from scratch: first login, tutorial, first team | Working: a brand-new player goes through the tutorial (guided battle, first team, free egg) and reaches the world map |
| 3 | The core loop: map, quests, battles and their rewards | Working: story battles start and end with checked rewards, drops, level ups, energy and first clear rewards; the tutorial finishes. Giving up, losing, continue capsules, energy and box items, and the item shop. |
| 4 | Cards: list, teams, selling, fusion, evolution | Working: team editing (five teams, three open), selling, fusion with level ups, evolution and simple limit breaks (one identical card). |
| 5 | Shop, eggs and gifts | Working: item shop, eggs (coins, friend points, tickets) and the gift box, all from the settings. |
| 6 | Daily rewards, calendar and events | Daily login calendar, Daily island, 40 events, auto battle, album and 89 missions, the prize wheel, the training zone, the tower, friends (made helpers kept as friends) and the PvP arena working (from the game files, with settings). Events can have dates (once or every year) |
| 7 | Everything adjustable from files | Working: shop products, prices and packs, companion team, box limit and every system above from `config.jsonc`, checked before start; `play catalog` lists the card and item numbers. |
| 8 | The game app: the patcher sets the server address, rebuilds and signs the app with a key made on your computer, and `play` runs it the first time | Working on an emulator and a phone |
| 9 | Game files with fingerprint checks | `play check` confirms the folder is complete. A tool that builds it from a copy of the game is open for contributors |
| 10 | First public release | The programs are built by GitHub when a version is tagged. Version 1.0.0 |
| 11 | Playing without a computer, also on 64-bit phones | Working: the patcher puts the server inside the app. See [without-a-computer.md](without-a-computer.md) |

Not planned for a step yet (open for contributors): runes and the smaller gaps in [pending.md](pending.md).

Later, if the community wants it: several players on one server.
