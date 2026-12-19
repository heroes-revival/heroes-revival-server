# Settings

All settings are in `config.jsonc`, next to `play`. The first start creates it with a note above every
setting. Change a value, save the file, and start `play` again. Settings are read only at start.

Lines that start with `//` are notes for people and are ignored. A comma after the last item of a list
is fine.

If a value is wrong, `play` does not start. It says which setting is wrong and why, for example:

```
config.jsonc: settings need fixing:
  - server.port must be between 1024 and 65535, not 80
```

Your save is never touched when this happens. To check the file without starting, run `play check`.

The settings name cards and items by number. `play catalog <folder>` writes `cards.csv`, `items.csv`, `enemies.csv` and `areas.csv` from your game files (including `tables/override` and the `battles` settings): every card with its name, stars, type, album place, numbers and whether its card picture, portrait and battle sprite exist (a card without a battle sprite shows a placeholder in battle), and every item with its name, picture and description, every enemy with what it gives and drops and where it appears, and every area with its first clear rewards and enemies. Open them in any spreadsheet.
If you delete `config.jsonc`, the next start creates a new one with the original values.

## Current settings

| Setting | Default | What it does |
|---|---|---|
| `server.address` | `"0.0.0.0"` | `"0.0.0.0"` lets phones on your network connect. `"127.0.0.1"` allows only this computer, for example for an emulator. |
| `app.make` | `true` | Make `app/heroes-revival.apk` with the patcher when `patch` is next to `play`. |
| `app.address` | `""` | The address the app talks to, like `http://192.168.0.20:18080`. Empty: this computer's network address, when it has just one. |
| `server.port` | `18080` | The port number. The patched game must use the same one. |
| `folders.save` | `"save"` | Where your progress is kept. |
| `folders.game_files` | `"game-files"` | Where the files prepared from your copy of the game are. |
| `time.zone` | `"local"` | Which time zone decides when a new day starts. `"local"` is your computer's; a name like `"America/Sao_Paulo"` also works. |
| `rewards.bits_multiplier` | `1` | Multiplies the Bits earned in battle (0.5 to 10). |
| `rewards.exp_multiplier` | `1` | Multiplies the experience earned in battle (0.5 to 10). |
| `player.default_name` | `"OP1337"` | The name shown until the player chooses one in the game (up to 12 characters). |
| `economy.energy_seconds_per_point` | `180` | Seconds for one energy point to come back (10 to 3600). |
| `economy.starting_box_slots` | `50` | How many cards a new player can keep (10 up to `max_box_slots`). Hard drives add 5 each. |
| `economy.max_box_slots` | `1010` | The most slots hard drives can reach (250 to 2000). The game's item text says 250; 1010 lets the missions for 150 and 200 hard drives be finished. |
| `economy.limit_break_bits` | `10000` | Bits for one limit break (0 to 1000000). |
| `economy.friend_points_per_battle` | 50 | Friend points for each battle won with a helper; twice as many when the helper is a friend. The result screen shows the same numbers. |
| `unknown_calls.mode` | `"answer_empty"` | What to do with requests the server does not know yet: `"answer_empty"` (keep going) or `"refuse"` (send an error; useful when developing). |

More settings will come as more of the game is added: shop contents, egg odds, events and their dates,
tower floors and so on. The goal is that anything a player might reasonably want to change can be changed
here, without touching code.

## Texts

`texts` changes texts of the game. `from` is the exact text in the game and `to` takes its place; an empty
`to` hides it. Parts like `%d` and `%s` are filled in by the game: keep them in the same order, or leave out
the last ones (`play check` tells you when they do not fit). The phone downloads the change and shows it
the next time the game is opened.

```
"texts": [{"from": "Loading... %d%%", "to": "Downloading game files..."}]
```

## Shop

`shop.products` lists the item shop in display order (default: 34 products). A product of the game's own shop table can be listed by its `id` alone; its item, count, price and name then come from the table, and `price` or `name` change them (`{"id": 4, "price": 50}`). Any other `id` (up to 99999) is a new product: a single item (`item`, `count`, `price`) or a pack (`contents`: cards and items written like rewards, up to 30 cards, plus a `price`), which the game buys as one. `name`, `caption` and `image` are optional; by default they come from the game's tables, a new item shows its own picture and a pack's description lists its contents. Prices are in premium currency, from 0 to 1000000. A product whose item or card is not in the game files is left out, and the start-up line says which; the default capacitors 137 to 141 need the added items of `tables/override`. Items other than batteries, hard drives and continue capsules are sold only on the shop screen (the popups offer just those). The game hides its real-money and VIP tabs.

## Eggs

`eggs` lists the eggs on sale, in display order. Each egg has:

| Field | What |
|---|---|
| `id` | The egg's number (not 4, the tutorial's free egg). |
| `name`, `caption`, `picture` | What the egg screen shows; `picture` picks one of the game's egg images. |
| `pay_with` | `"coin"`, `"friend_points"` or `"item:<number>"` for a ticket item. |
| `star_chance_percent` | Each star's share, like `{"1": 30, "2": 22}`. A card's stars are its rarity plus one. Inside a star every card has the same chance. |
| `cards` | Optional list of card numbers. Without it the egg holds every album card of the stars that have a chance. |
| `packs` | 1 to 3 ways to buy: `cards`, free `bonus` cards and `price`. |

Cards whose picture is missing from the game files are left out. If an egg can hatch nothing, `play` says which egg and does not start.

## Missions

`missions` lists the goals on the missions screen (default: 89). Each has an `id` from 1 to 2047 (never reuse one: a save remembers the ids it collected), a `goal`, a `target`, the `description` shown and a `reward` (`what`: `coin`, `bits`, `friend_points`, `item` or `card`, plus `number` for items and cards, and `count`). Goals the server counts: `level`, `album` (cards in the album), `rarity_team_win` (battles won with five different cards of one `rarity`, stars minus one), `hard_drives_used`, `premium_egg_cards` (cards from eggs paid with premium currency) and `daily_island` (days on which every battle of one Daily island quest was won). `friends` with `"friends": "in_game"` counts the friends kept and `tower_tier` the tower tiers cleared; `friends` with `"social"`, `flash_events` and `race_events` stay at 0. A card reward is given even when the box is full. An empty list hides the missions button.

## Friends

There are no other players, so the server makes the helpers offered before each battle. `friends.suggestions` (1 to 10) new ones come with every search, each with a team of five cards picked from `friends.cards`, with stars and levels that follow the player's level; a helper lends its first card. Up to `friends.max_friends` (1 to 100) can be kept as friends, and they stay the same afterwards. `friends.companion` is offered first until kept: `name`, the `level` shown and a `team` of 1 to 5 cards (`card` and `level`, 0 meaning the card's highest level). The first card helps in battles; the whole team fights in friendly arena fights. A kept companion always follows the current settings, so it can be renamed or given another team at any time (for example, your own name and favourite cards). Every card in these lists must exist in the game files and have all its pictures in the game, or battles show blank sprites; the start-up line names any card missing a picture (see `play catalog`). The default list only has cards known to be complete.

## PvP arena

`pvp` is the arena, open from player level `minimum_level` (default 10). The server makes the opponents: three at a time (weaker, even and stronger, with points 200 below, equal and 200 above the player's), new ones with each refresh, which is free. A win gives `win_points` and a loss or quitting takes `loss_points` (never below 0); each opponent can be fought once per season. A season lasts a week, Monday to Sunday, and starts from 0 points. `seasons` lists the prize marks of each week, used in turn (the first season starts on Monday 2026-11-23): `{"points": 1500, "prizes": [...]}`, with prizes written like mission rewards. Reaching a mark puts its prizes in the arena's prize box, where they wait until taken. A prize whose card or item is missing from the game files is replaced by its `instead`; without one the server refuses to start. A friendly fight against a friend gives `friendly_bits` Bits when won and no points. `name` and `caption` are the texts shown.

## Tower

`tower` is an endless tower open from player level `minimum_level` (default 20), with `tiers` of four battles (3, 4, 5 and 6 rounds), up to 50. Each tier's enemy is the next card of `enemies` (repeating in order), with hit points, attack and defense raised by `stat_step_percent` for every tier above the first. The first battle won in a tier pays `prize_bits` Bits and `prize_coins` premium currency once; `prize_overrides` changes one tier's prize. Winning a tier's last battle leads straight into the next tier; after the last tier the tower ends. `name` and `caption` are the texts shown. No energy is used.

## Training zone

`training` opens at player level `unlock_level` (default 10) with `slots` (1 to 3). A card in a slot gains `exp_per_step` experience every `seconds_per_step` seconds (default 2 a second) up to `max_level` (default 40, or the card's own limit if lower). Collecting gives one level and starts the slot's clock again; taking a card out gives every level it finished. Leftover experience is not kept. Only creature cards train, never one in a team, and a card in training cannot be sold, fused, used as material or put in a team.

## Prize wheel

`gear_spin` is the wheel on the home screen. With `open`, one spin is free every `free_every_hours` (default 6). While waiting, a spin costs `paid_first_bits` Bits (default 1100), then `paid_step_bits` more each time (default 1100), until the free spin is back and the price starts over; 0 turns paid spins off. `prizes` holds up to 12 slots (`what`, `number`, `count` as in rewards, plus `weight`: how often it comes up compared with the others). When the prize won does not fit (a full box), nothing is paid and the game shows an error.

A mission's card reward can carry `instead`, a currency or item given when that card is not in the game tables (for example a card that only an override in `game-files/tables/override/` adds). The default list uses it for the level 510 to 600 missions.

## Auto battle

`auto_battle` (default `true`) shows the auto battle button in the story quests after the tutorial and in the events, for battles already won. The original data allows it nowhere; the Daily island keeps manual battles.

## Events

`events.open` (default `true`) shows the events listed in `events.quests`, all year unless they have dates. Each entry names a `quest` from the game files and its `page`: 0 is the events page itself, and 20 (seasonal), 21 (story) and 22 (extra) are the pages its "Events" portals open (any page from 20 to 29 can hold events). Optional:

- `difficulty_groups`: keep only these groups of battles. The default keeps only the beginner group of quest 940: with all three the game froze when entering the event a second time.
- `stage_by_stage`: the island starts the first stage not won yet (for events whose stages follow one another).
- `start` and `end` (`"2026-12-24 18:00"`, in `time.zone`): show the event only in that window. Either can be left out. The game hides the event outside the window by the server clock it receives (in UTC, so the window is converted), and the server refuses battles started outside it; a battle already started can still be finished.
- `every_year`: repeat the window each year; the year written is ignored and the window may cross the new year (for example from 20 December to 6 January). The next window is picked automatically, without restarting `play`; the game downloads the new dates the next time it opens.

The events page needs at least one quest of type 4 on page 0 with no dates (quest 940 in the default list); `play` refuses to start without one, because the game cannot draw the page. Quests of type 3 whose battles come in several difficulty groups are shown as type 1, because type 3 does not remember the difficulty picked. Opening scenes missing from the app are skipped. Battles are open when the event's earlier stage was won (or none is needed); a battle whose enemy table is incomplete in the game files is refused.

## Battles

`battles` changes the game's battle tables before the server reads them and the game downloads them, so both use the same values. `battles.enemies` changes an enemy's `card`, `card_chance`, `item_set`, `item_chance`, `exp` and `bits` (fields left out keep the game's value; `card` or `item_set` 0 means nothing). `battles.item_sets` adds or replaces the item an enemy drops at each rank (1 to 10; fewer items repeat the last). `battles.first_clear_rewards` replaces the rewards for winning an area the first time, which on the Daily island come back every week. Chances use the game's own unit: the game rolls the drop itself (the server only checks that the reported drop was possible), and the exact odds are not known, so start from the values in `play catalog`'s `enemies.csv`. Every card, item, enemy and area must exist in the game files, or the server does not start and says which.

## Daily island

`daily_island.open` (default `true`) opens the seven Daily island quests on the events page; the game picks the day's quest from the phone's date. Their battles are open from the start and their rewards can be won again every week (weeks start on Monday in `time.zone`). Quests whose opening scene is not in the app play without it. With `false` the island stays closed and its battles are refused.

## Daily login

`daily_login.calendar` picks one of the 30 day calendars in the game files (default 9, the last one the game used). One reward per day: the day changes at midnight in `time.zone`, missed days are not made up, and after day 30 the calendar starts again. `daily_login.premium_multiplier` (default 5) multiplies the premium currency rewards of the calendar.

## Gifts

`gifts` lists presents every save receives once, in the gift box on the home screen: `{"id": 1, "what": "coin", "count": 1000}`. `what` is `coin`, `bits`, `friend_points`, `item` or `card` (items and cards also need `number`). Each present needs its own `id` from 1 to 999999. Adding a present with a new id sends it to every save, old ones included; never reuse an id. The default is a welcome present of 1000 coins.

## For contributors: adding a setting

1. Add the field to `Config` in `internal/config/config.go`.
2. Add it, with a plain-language note and its allowed range, to `internal/config/default.jsonc`.
3. Check its value in `Validate`. Reject anything the game cannot handle: values the game does not
   support can freeze it without any message.
4. Add a line to the table above and a test with a good value, a bad value and an out-of-range value.
