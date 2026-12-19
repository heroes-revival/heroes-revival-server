# Game table format

The game keeps its facts (cards, quests, enemies, levels) in tables inside the data
bundle. The server reads them from the player's own game files; nothing from them is
copied into this project.

## File layout

Every `.tbl` file is:

| Bytes | What |
|---|---|
| 0-3 | The number `0x31071220`, which marks a game table |
| 8-11 | How many records follow |
| 12-31 | Other header values, kept as they are |
| 32 onwards | The records, all the same size, one after another |

The record size is the body size divided by the record count. All numbers are 32-bit,
little-endian. `internal/tbl` reads and writes these files.

## Fields the server uses

Offsets are from the start of a record.

| Table | Field | Offset |
|---|---|---|
| `card.tbl` | card id, species key | 0x00, 0x04 |
| | growth type (8 = cannot evolve), rarity, leader capacity | 0x20, 0x24, 0x2C |
| | level limit, hp, attack, speed, defense, support | 0x30, 0x34, 0x38, 0x3C, 0x40, 0x44 |
| | attribute, sell price per level, picture | 0x68, 0x7C, 0x80 |
| | limit breaks allowed, growth type after the table limit | 0x988, 0x98C |
| `card_levelup_param.tbl` | id, growth type, route, zone (level thirds 0-2), then hp, attack, speed, defense, support added per level | 0x00 to 0x20, one every 4 bytes |
| `card_exp_table.tbl` | id, level, exp for this level, total exp to reach it | 0x00 to 0x0C |
| `card_evolution.tbl` | id, base card, target card, attribute for slots 1-5 (-1 = unused), minimum level for slots 1-5, item, item count | 0x00 to 0x38, one every 4 bytes |
| `card_evolution_material.tbl` | id, recipe, slot (1-5; 0 = unused row), species key, minimum level | 0x00 to 0x10 |
| `card_exceed_limit.tbl` | id, card, resulting card, limit breaks done, material for slots 1-5, item, item count, disabled | 0x00 to 0x2C, one every 4 bytes |
| `quest.tbl` | quest id, the battle its island starts | 0x00, 0x04 |
| | type (0 = story, 10 = Daily island), opening scene (pro_NNNN.zip in the app), world map page, start and end dates (text, 24 bytes each) | 0x408, 0x414, 0x428, 0x42C / 0x444 |
| `quest_area.tbl` | area id, quest id | 0x00, 0x04 |
| | difficulty group (scenario id), area to win first | 0xC20, 0x1024 |
| | rounds, energy cost | 0xC10, 0xC14 |
| `enemy_tableset.tbl` | id, area, round (-1 = any round), enemy group, lowest rank, highest rank, fewest enemies, most enemies | 0x00 to 0x1C, one every 4 bytes |
| `enemy_encount.tbl` | id, enemy group, enemy id, chance, correction, boss flag, item, item chance | 0x00 to 0x1C, one every 4 bytes |
| `enemy_param.tbl` | enemy id | 0x00 |
| | rank type, size, hp, turns, attack, defence, attribute, exp, Bits, picture, card, card chance, drop set, item chance | 0x68 to 0x9C, one every 4 bytes |
| `enemy_dropset.tbl` | id, then the item for ranks 1 to 10 | 0x00, 0x04 to 0x28 |
| `enemy_rankset.tbl` | id, rank type, rank, then multipliers for hp, turns, attack, defence, exp, Bits, card chance, item chance (10000 = x1) | 0x00 to 0x28, one every 4 bytes |
| `quest_reward.tbl` | id, area, type, object, count; removed (1 byte, 1 = the game removed this reward) | 0x00 to 0x10, 0x14 |
| `exp_table.tbl` | id, level, exp for this level, total exp to reach it | 0x00 to 0x0C |
| `parameter_table.tbl` | id, level, max energy, max friends, max team cost | 0x00 to 0x10 |
| `shop_product.tbl` | product id, name (202 bytes) | 0x00, 0x04 |
| | item, quantity, price, discount price, deleted | 0xD0 to 0xE0, one every 4 bytes |
| `item.tbl` | item id, name (202 bytes), description (0x802 bytes) | 0x00, 0x04, 0xCE |

First clear reward types: 1 card, 2 item, 3 Bits, 4 friend points, 7 premium currency ("coin").

## How battle rewards are worked out

The game picks each enemy's rank within the round's range. The rank multiplies the
enemy's exp and Bits (in 32-bit floating point, then truncated). An enemy can drop
its card when `card chance / 100 * card multiplier / 10000` is at least 1, or the drop
set's item for its rank under the same rule with the item chance. Each enemy drops at
most one thing. `internal/masters/encounter.go` holds the check.

## login_bonus.tbl

The daily login calendars. Records of 24 bytes: id, calendar number, day (1 to 30), reward type, object, count (six little-endian 32-bit integers). Reward types are the same as everywhere: 1 card, 2 item, 3 Bits, 4 friend points, 7 premium currency.

## const_code_generic.json (added by the server)

A settings table the original data does not have: `{"table": [{"id", "category": 0, "delete_flg": 0, "name", "value"}]}`, values as text. The game reads each name with its own default when it is absent. `play` writes it (rule "game settings" in `internal/bundle/settings.go`, rows listed in `cmd/play/main.go`): no purchase screens, no social network popups, the speed x2 reminder off (it opens on a shop item the shop does not sell and crashes the game) `battle_reward_friend`, the friend points the result screen shows, `all_events_enabled`, which turns the events page slots into portals to pages 20 to 29, and `autobattle_enabled`, the auto battle button, `enable_missions`, the missions button, and with training open `training_nb_slots`, `training_unit_time`, `training_unit_xp` and `training_max_lvl_<rarity>`.

## quest.json and quest_area.json

The game also reads quests and quest areas as JSON (`{"table": [rows]}`), and only that form has some
quest fields: `autobattle_mode` (1 = auto battle in battles already won), `min_level` and `has_leagues`.
`play` therefore turns `quest.tbl` and `quest_area.tbl` into JSON as the last step of building the bundle
(rule "quests as JSON", `internal/bundle/questjson.go`) and sends no `.tbl` for them. Quest keys: `id`,
`type`, `background_image_id` (0x40C), `event_skit_id` (0x414), `event_skit_count` (0x418), `banner_id`
(0x41C), `ranking_id` (0x420), `pattern_id` (0x410), `manage_id` (0x04), `max_energy` (0x424),
`world_map_page`, `name` (0x08, 0x3FE bytes), `start_date`, `end_date`. Area keys: `id`, `quest_id`,
`background_image_id` (0xC0C), `round` (0xC10), `use_ap` (0xC14), `scenario_id` (0xC20),
`pop_up_table_flag` (1 byte at 0xC1C), `manage_id` (0x08), `scenario_flg` (1 byte at 0x1022),
`before_quest_area_id` (0x1024), `end_production_flag` (0x1028), `max_items` (0x102C), `max_digimon`
(0x1030), `max_drops` (0x1034), `name` (0x0C, 0x3FE bytes), `caption` (0x40A, 0x802 bytes),
`scenario_name` (0xC24, 0x3FE bytes).

