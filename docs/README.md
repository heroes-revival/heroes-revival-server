# Documentation index

Everything known about how the game works, how its server works and what they say to each other.

## I want to...

| Goal | Start here |
|---|---|
| Play | The patcher's [step by step guide](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/player-guide.md) |
| Know where the game files come from | [Where can I get the game files?](https://github.com/heroes-revival/heroes-revival-patcher/blob/main/docs/get-the-game-files.md) |
| Know what works | [What works and what does not](status.md) |
| Change cards, items, level or currencies | [Trainer](trainer.md) |
| Change the rules: shop, eggs, events, drops | [Settings](configuration.md) |
| Understand the whole thing in five minutes | [How it works](how-it-works.md) |
| Make a port, or a game of your own based on it | [Formulas](game/formulas.md), [battle](game/battle.md), [getting cards](game/getting-cards.md) and the [tables](game/tables.md). Use your own art, names and data: the original ones belong to their owners |
| Continue the project | [Pending work](pending.md), then the [porting guide](porting-guide.md) |

## How the game works

| Page | What it answers |
|---|---|
| [Architecture](game/architecture.md) | What the phone decides, what the server decides, how data reaches the phone |
| [First start](game/first-start.md) | From opening the app to the map: downloads, login, each tutorial step, and what makes it freeze |
| [Battle](game/battle.md) | Teams, the card queue, chains, affinities, skills, enemies |
| [Formulas](game/formulas.md) | Battle rewards, experience, growth per level, fusion, evolution, box, energy |
| [Getting cards](game/getting-cards.md) | Drops, first clear rewards, eggs and what is known of their odds |
| [Dates and events](game/dates-and-events.md) | Time windows, the 2038 limit, event pages, difficulty groups, login calendar |
| [Scenes and pictures](game/scenes-and-pictures.md) | Why story scenes were cut off, where battle pictures come from |
| [Glossary](game/glossary.md) | The words used in these pages |

## How the server works

| Page | What it answers |
|---|---|
| [How it works](how-it-works.md) | A request from the phone to the answer, and where each thing is in the code |
| [Playing without a computer](without-a-computer.md) | The same server inside the app |
| [Your save](your-save.md) | Where progress is kept, backups, moving it |
| [Game files](game-files.md) | The folder the player supplies |
| [Why Go](why-go.md) | The language chosen |
| [Roadmap](roadmap.md) | How the server was built, stage by stage |

## What they say to each other

All in [the protocol page](protocol.md): the shape of a [request](protocol.md#requests) and of an [answer](protocol.md#answers), and each call with its number:

| Part of the game | Calls |
|---|---|
| Start, login, home, name, tutorial | 50, 0, 88, 65, 33, 34, 35, ping |
| Cards: list, teams, sale, fusion, evolution, limit break | 16, 11, 12, 14, 15, 17, 18 |
| Story battles | 46, 39, 40, 44 |
| Eggs | 24, 27, 25 |
| Shop and items | 28, 29, 30, 36 |
| Gifts and daily login | 88, 5 |
| Friends | 46, 8, 10, 6, 66 |
| [Missions](protocol.md#missions) | 68 |
| [Prize wheel](protocol.md#prize-wheel) | 88, 90 |
| [Training zone](protocol.md#training-zone) | 83 |
| [Tower](protocol.md#tower) | 91 to 94 |
| [Arena](protocol.md#pvp-arena) | 69 to 82 |
| [Runes](pending.md#runes) (not handled) | 102, 103 |

## The game's tables

| Page | What it answers |
|---|---|
| [Table format](data-formats.md) | The file layout, the fields the server reads, the tables it adds |
| [Tables in detail](game/tables.md) | Every known field of the main tables |
| [Example tables](game/example-tables.md) | Invented rows that show how the tables join |

## How sure we are

The pages under `game/` mark what they say:

- **CONFIRMED**: checked directly, by reading the original app's code or watching it run.
- **INFERRED**: well supported, not proven.
- **UNKNOWN**: an open question; do not take it as fact.
- **RECONSTRUCTED**: a rule chosen because the original was lost. It works, but it is not history.
- **ACCEPTED**: the game behaves well with this value. It does not prove the original server sent it.

They describe the global Android version 1.0.52 (`app_ver` 2.220). Some table layouts were read from an iOS 1.0.13 build of
the same game. All examples use invented values.
