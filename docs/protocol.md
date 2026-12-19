# How the game talks to the server

This is the part of the conversation between the game and its server that is needed to write handlers.

## Requests

- Plain HTTP, no encryption.
- Each request is a `POST` to an address like `/questAPI.php?action=quest_start`.
- The body is a web form with these fields:

| Field | What it is |
|---|---|
| `action` | The request name, also in the address. |
| `params` | A JSON object with the actual request. |
| `token`, `tsec` | A signature and a time value. This server does not need to check them. |

Every `params` object carries the same basic fields, plus the ones for that request:

```json
{ "apiID": 39, "user_id": 123456789, "lang": "1", "sys": 2, "app_ver": "2.220", "quest_id": 4 }
```

`sys` is the system (2 = Android), `lang` the language, and `protocol`, `ver` and `app_ver` never change within one version of the
app. `apiID` is the request number. The game uses it to match each answer to its request.

## Answers

Always a JSON object:

```json
{ "result_code": "s90001", "result": { "...": "..." } }
```

- `result_code` is a short status. Each request expects a specific one. Some expect an empty string.
- `result` holds the data the game reads.

## Rules learned the hard way

1. **Types matter.** Numbers must be numbers and text must be text, or the game reads a default value.
2. **Missing fields become defaults** (0, -1 or empty).
3. **Field order does not matter**, names do.
4. **Lists replace.** Send complete lists where the game expects them.
5. **Unsupported values can freeze the game** with no message at all. When in doubt, test on a phone.

## Known requests

The list grows as handlers are added. Requests answered by this server today:

| Number | Request | Status sent back | Notes |
|---|---|---|---|
| 0 | `homeAPI/login` | `s70000` | The whole account. Covers a new player for now. Carries `serverTS`. `action_point_recover_time` must be above 0: the game divides by it, and without it the tutorial freezes at its first message. `pvp_enabled` must be 1: the map's top bar needs an image the game only makes when PvP is on. `max_digimon_count` must be sent: the game reads 0 otherwise and refuses every battle because the box looks full. Energy is `action_point` (now), `max_action_point` (from the level table), `action_point_recover_time` (seconds per point, `economy.energy_seconds_per_point`) and `time_to_max_action_point` (seconds until full). |
| 50 | `commonAPI/get_image_list` | `S20000` | Files to download: the data bundle first, then pictures. `server_time` goes next to `result`. |
| 33 | `registAPI/regist_name` | `s110000` | Saves the player's name (up to 12 characters). |
| 35 | `registAPI/tutorial_step` | empty | Records tutorial progress; never moves backwards. |
| 34 | `registAPI/tutorial_complete` | empty | The first team after the guided battle (up to five cards with their places). They become the first owned cards, once. |
| 25 | `gashaAPI/buy` | `s50000` | Opens an egg. `gasha_id` "4" is the tutorial's free egg (asking again returns the same gift). Others are the configured eggs: `offer_id` picks the pack (0 to 2), `multiple` is 1 for packs of several cards, `free` must be 0. Pays with coins, friend points or a ticket item; refused when the box cannot hold the pack. Answer: `new_cards`, every card, the full item list (`user_item`), `coin`, `gasha_point` (friend points), `is_100gasha` 0. |
| 16 | `cardAPI/list` | empty | Every owned card. The game rebuilds the teams from each card's `deck_status0..4`, so `decks` is empty. Also the team choices `use_deck_no`, `pvp_use_deck_no`, `pvp_def_use_deck_no`. |
| 11 | `cardAPI/deck_edit` | `s10000` | Replaces the teams. `decks` lists every open team (three at first, five at most) as `{user_card_id, deck_status}` rows: the place 1 to 5, in order, places may be skipped, a team may be empty, one card may be in several teams. Plus the three team choices. Answer: the same teams and choices. Not allowed during a battle. |
| 12 | `cardAPI/sell` | empty | Sells cards (`sell_list` of `{user_card_id}`) for the card table's price times the card's level, the number the game shows. Team and locked cards cannot be sold. Answer: `gold` and the cards left. |
| 14 | `cardAPI/union` | (none) | Fusion: feeds 1 to 5 cards (`sacrifice_cards`) to `base_user_card_id`. Cost 100 Bits × base level × materials. Experience: sum of (100 × leader capacity + 100 × level) over the materials, × (10 + rarity weights), × a bonus for materials of the base's attribute, ÷ 100. Levels come from the card experience table, numbers grow by the level-up table. The answer has no `result_code`: `base_card`, `great_success_flg` (always 0 here), `gold`, `cards`, `tutorial_fusion_info`. |
| 15 | `cardAPI/evolution_union` | (none) | Evolution: a card at its level limit (outside teams, unlocked, no limit breaks) becomes the recipe's target at level 1, keeping its id. Materials go in `sacrifice_cards` slots `user_card_id1..5`; each slot needs a given species or attribute and a minimum level. Uses the recipe's item. Cost 200 Bits × the sum of all levels. Refused when the game files have no picture for the new card. Answer (no `result_code`): `evolution_card`, `cards`, `item`, `decks`, `gold`. |
| 18 | `cardAPI/exceed_limit_union_preview` | (none) | Shows a limit break without doing it: `exceed_limit_card`. |
| 17 | `cardAPI/exceed_limit_union` | (none) | Limit break: a card at its level limit plus one identical card (slot 1) raises the limit by 5 and `exceed_point` by 1, up to 4 times. Costs `economy.limit_break_bits` Bits, 10,000 by default (the original cost is not known). Recipes that need other cards or items are not supported yet. Answer (no `result_code`): `exceed_limit_card`, `cards`, `item`, `gold`. |
| 24 | `gashaAPI/list` | empty | Eggs on sale (`future` 0): one category per configured egg with its packs (`object_count_*` prices, `get_card_count_*` cards, `bonus*`), `charge_flg` (0 friend points, 1 coins, 2 the item in `object_id`) and show dates that must end before 2038. Coming eggs (`future` 1): always none. |
| 27 | `gashaAPI/list_all_active_digimons` | `S50000` | What each egg holds: `gasha_info` of `{gasha_id, digimon_list: [{card_id, weight}]}`. |
| 88 | `commonHomeAPI/common_home` | `{}` | Home screen summary. Note the status is an empty object, not a string. An empty `friendpoints_list` opens the map. When presents wait, `gift_box_list` is `{gift_box_list: [...], invite_count: 0}`, each present `{id, category 0, type, object_id, count, card_level 0, route 0}` (type 1 card, 2 item, 3 Bits, 4 friend points, 7 premium currency). With a login calendar loaded, the status object holds `daily_login`: `"s70004"` when today's reward waits (the game then shows the calendar), `""` otherwise; `result.daily_login` is `{gift_box_list, login_bonus_flg, login_bonus, login_bonus_group_no, login_bonus_group_availability 1}`, where `login_bonus` is the day offered (or the last day taken) and the reward is a present with `route` 10, taken with call 5. |
| 5 | `giftAPI/get_all` | empty | Takes the presents in `gift_box_ids`. Answer: the presents taken (`gift_box_list`), every card, `item`, `coin`, `gold`, `friend_point`, `invite_count`, `max_digimon_count` and energy. |
| 28 | `shopAPI/list` | empty | The item shop (`shop_product`): id, name, caption, image, item, quantity, price. From the settings. A pack has `item_id` and `quantity` -1 and its contents in `shop_multi_product_item` (`type` 1 card or 2 item, `object_id`, `count`). |
| 30 | `shopAPI/multi_buy` | `s120000` | Buys a pack (`shop_product_id`, `free_tickets` 0), refused when the box has no room for its cards. Answer: `buy_cards` (the new cards) and every card, `buy_item` (the items bought) and every item, `coin`, `bucket` 0 and the products. |
| 29 | `shopAPI/buy` | `s120000` | Buys one product with the premium currency (`coin`). `context` says where: `shop_menu`, `not_enough_menu` (energy popup), `game_over_menu` (only the continue capsule, during a battle) or `upgrade_menu` (a hard drive bought and used at once). Items other than batteries, hard drives and continue capsules only from `shop_menu`; packs are refused here. Answer: the item and its new stock, `coin`, energy, box size, the full item list and the products. |
| 65 | `homeAPI/show_coins` | `S70001` | Refreshes the balance: the whole login answer plus `shop_product`. |
| 46 | `friendAPI/search2` | empty | Players who can help in the next battle (`user`, each with `search_user_id`, `is_friend` and its `leader_card`). There are no other players, so the server makes them: the companion from the settings first (until kept as a friend), then new made players with every search, plus the friends kept, except those in `exclude` (bare ids, or rows with `exclude_id`). With the friend list full only the friends come, so the game never offers to add one more. A resent search (same tick) gets the same list. |
| 8 | `friendAPI/apply` | `s40000` | Keeps `request_id` as a friend, at once: a player of the last search (`apply_context` `search_id`) or the helper of the last battle won (`battle_end`). The answer has no `result`. |
| 10 | `friendAPI/approve` | `s40000` | Accepts a friend request; made players are friends at once, so it only confirms one kept. Answer: `friend`, the friends. |
| 6 | `friendAPI/delete` | `s40000` | Stops being friends with `friend_user_id`; it is no longer offered. Answer: `friend`, the friends left. |
| 66 | `friendAPI/get_friends` | `S40000` | The friends screen: `friends`, `invites_2_me`, `invites_from_me` and `friends_fb`, each `{result: {user: [...]}}`; only the first is ever filled (`friend_user_id` instead of `search_user_id`). |
| 39 | `questAPI/quest_start` | `s90001` | Opens a battle. The game sends the area, the team and the enemies it picked (`enemy`, in order). The server checks that the area is open and that its tables can produce that lineup, then takes the energy. `autobattle_available`/`autobattle_used` are accepted only in a cleared area of a quest that allows auto battle (the original files allow it nowhere). `friend_user_id` must be a helper of the last search or a friend (without it, the companion helps). Answer: the team (`decks`, each card with `deck_status`), the helper's leader (`friend_card`) and the energy. A resent start does not cost twice. |
| 40 | `questAPI/quest_end` | `s90002` | Closes a won battle. The game reports `exp`, `gold` (Bits), dropped `card` ids and `item` lines. The server accepts it only if some choice of enemy ranks gives exactly that experience, at least that many Bits, and every drop from a different enemy. Answer: new totals, the new cards, the full item stock and the cleared areas (`quest`, `step` 2). A level up refills energy. First clear rewards are kept at once and show at the next login. `tutorial_fusion_info` `{step: 2}` marks the fusion lesson as done, so the Training Zone and Gear Spin buttons appear (the game forgets this lesson each time it starts). |
| 44 | `questAPI/give_up` | `s90006` | Closes a battle that was quit (`give_up_context` `opt_give_up`) or lost (`game_over_reminder`, `game_over_popup`). The game sends the enemies met so far (`enemy`, missing when quitting before the first one) and the cards it had seen dropping (`card`); both must fit the battle. Nothing is earned and energy is not given back. Answer: `gold`, `coin`, `friend_point`, the energy fields and `item_count` (the continue capsule stock). |
| 36 | `itemAPI/use` | `s80000` | Uses one item (`item_id`, `count` 1, `context`). Small battery (1): half the maximum energy. Battery (2): full energy. Hard drive (3): 5 more box slots, up to `economy.max_box_slots`. Continue capsule (33): only in the battle in progress; the game itself restores the battle. Answer: energy, `max_digimon_count` and the full item list (the game rebuilds its bag from it). |
| — | `pingAPI/ping` | empty | Keep-alive. |

How the game uses these calls at the first start: [first-start.md](game/first-start.md). Words used here: [glossary.md](game/glossary.md).

### Fields the game sends

Beyond the fields every request has. Calls not listed here send nothing else, or their fields are described above and below.

| Number | Fields |
|---|---|
| 0 | `android_uiid`, `store_name` |
| 5 | `gift_box_ids[]` |
| 8 | `request_id`, `apply_context` |
| 11 | `decks`, `use_deck_no`, `pvp_use_deck_no`, `pvp_def_use_deck_no` |
| 12 | `sell_list[{user_card_id}]` |
| 14 | `base_user_card_id`, `sacrifice_cards[{user_card_id}]` (1 to 5) |
| 15 | `base_user_card_id`, `item_id`, `item_count`, `evolution_id`, `sacrifice_cards{user_card_id1..5}` |
| 24 | `future` |
| 25 | `gasha_id`, `multiple`, `offer_id`, `free` |
| 29 | `shop_product_id`, `context`, `free_tickets` |
| 33 | `name` |
| 34 | `decks[]` |
| 35 | `tutorial_step` |
| 36 | `item_id`, `count`, `context` |
| 39 | `quest_id`, `quest_area_id`, `friend_user_id`, `use_deck_no`, the auto battle flags, `enemy[]` |
| 40 | quest, area, friend and team ids, `enemy[]`, `card[]`, `item[]`, `exp`, `gold`, `friend_point`, `missions_progress`, `fight_turns`, the time taken and some flags |
| 44 | `quest_id`, `quest_area_id`, `continue_count`, `enemy[]`, `card[]`, `give_up_context` |
| 46 | `invite_id`, `friends`, `fb`, `all`, `current_team`, `exclude[]` |
| 88 | `send_login_bonus` |
| ping | `user_bucket`, `o_type`, `aux`, `value` |

Each entry of the file list in the answer to 50 has `file_name`, `mode`, `md5` and `lang`; the game downloads a file when its `md5`
differs from the copy on the phone.

### Missions

| API | Call | Status | What it does |
|---|---|---|---|
| 68 | `missionAPI/get_missions_list` | `S15001` | Lists the missions: `missions` of `{mission_id, display_id, status (0 open, 1 ready, 2 collected), client_progress_count, client_progress_max, reward_type, reward_object_id, reward_count, description, description_param}`, `missions_to_collect`, empty `daily_missions` and their timers. With `reward_collect` 1 it first collects `reward_mission_id`, then also sends the whole account in `result.result` (the same block as login), `update_player_info` 1 and `reward_info`. A mission collected already answers the same way without `reward_info` and pays nothing. Daily missions are refused. |

### Prize wheel

| API | Call | Status | What it does |
|---|---|---|---|
| 88 | `commonHomeAPI/common_home` | | Carries `wheel_spin`: `{spinId, requireFB, cost{id,oid,type,count}, freeSpinTimeStamp, endTimeStamp, prizes[{id,oid,type,count}]}` (times in UTC, `Y-m-d H:M:S`). |
| 90 | `spinningWheelSpinAPI/spin` | `S20000` | Spins with `spin` = the `spinId` offered. Answers the whole account in `result.result` and `wheel_spin` with `reward{id}` (the slot, from 1). An earlier `spin` is a resent call and gets the same slot again. `E90006` when the spin cannot be paid, `E60001` when the prize does not fit. |

### Training zone

| API | Call | Status | What it does |
|---|---|---|---|
| 83 | `trainingZoneAPI/training_get` | `S18001` | Without params: opens the zone. With `training_slots` (every slot, `{id, inventory_id}`, -1 = empty): changes the cards. With `slot_levelup_id` too and the slots unchanged: collects one level from that slot. Answers `training_slots` of `{id, inventory_id, date (Unix seconds), cost, cost_free_tickets, min_lvl, speed}`, `slot_levelup_id` (the slot that gave a level, else -1), `slot_unlocked_id` -1, `update_player_info` 1 and the whole account in `result.result`. Login carries `training_slots` once the zone is open. |

### Tower

Every tower call answers `S20001`. Battles are numbered from 0, four per tier (`tier` = 1 + `battle` / 4); the quest is 21001.

| API | Call | What it does |
|---|---|---|
| 93 | `towerBattleShowAPI` | The menu: `last_tier` and `last_battle` the player may start (0 and -1 while locked), `wanted`, `wanted_expire` and empty lists. |
| 91 | `towerBattleStartAPI` | Opens battle `battle` with team `use_deck_no` (a tier is entered from its first battle; the same call again resumes it): `decks`, `round_enemies` (one list of enemy ids per round; the last holds the bosses), energy and `continue_price`. |
| 92 | `towerBattleContinueAPI` | A win: `exp`, `gold`, `enemy` (every round but the last) and `bosses` must match the battle, and `exp` and `gold` stay within the game's own limit (per enemy 25 per battle number, the last round two more, at most 5000). Answers the account in `result.result`, `tier_gift` (the tier's prize, on its first win), `max_tier`, `max_battle` and the next battle's `round_enemies`, which the server opens at once (empty after the last tier). |
| 94 | `towerBattleLoseAPI` | Ends the battle in progress (`give_up_context` `lose`, `opt_give_up` or `opt_give_up_continue`); without one it changes nothing. Answers the account. |

The bundle gets `tower_card.json`, `tower_custom_tier.json` and `tower_tier_reward.json`, the tower quest (type 20) with its text area, the `tower_*` settings, and a quest -1 with a window in the future. The game looks quest -1 up at start-up after CONTINUE was pressed at the very end of the tower; without it, it crashes at every start.

### PvP arena

Every arena call answers `S17001`. The arena is quest 18001, area 18002; opponents and prizes get ids from 14000000. The login carries `pvp_enabled` 1 and the arena energy (`pvp_action_point_refill_date` 0, `pvp_max_energy_points` 80, `pvp_energy_point_time` 300), which is never spent.

| API | Call | What it does |
|---|---|---|
| 69 | `pvpMatchmakingListAPI/pvp_list` | The arena screen: `user_info` (points, rank, `matchmaking_refresh_date`), `matchmaking_list` (three opponents: the leader's `card_*` numbers, `team` with the other four, `status` 1 to fight or 0 already fought, the points a win or loss gives), the season's `rewards` (marks with their `items`), `prize_inbox` and `serverTS`. Never `created_at`: a value different from the login's sends the game back to the title screen. |
| 73, 74 | `pvpMatchmakingRefreshAPI/pvp_refresh`, `pvpMatchmakingRefreshWithCollectAPI/pvp_refresh_with_collect` | New opponents (free; not during a fight). Answer: as 69. |
| 81 | `pvpQuestStartAPI/pvp_quest_start` | Opens a fight against `opponent_id` (`friendly` 0). The same start again resumes it. Answer: `speed2x_pack_nb` -1. |
| 82 | `pvpQuestStartFriendlyAPI/pvp_quest_start_friendly` | Opens a friendly fight against a friend (`friendly` 1). Answer: also `friendly_opponent`, shaped like a matchmaking opponent with no points at stake. |
| 70, 71, 72 | `pvpQuestEndAPI/pvp_win`, `pvpQuestGiveupAPI/pvp_lose`, `pvpQuestGiveupAPI/pvp_giveup` | Ends the arena fight: points up or down; reaching a mark fills the prize box. Ending it again changes nothing. Answer: as 69. |
| 75 | `pvpLeaderboardListAPI/pvp_leaderboard_all` | `global_leaderboard` and `league_leaderboard` (the player and the season's first opponents), `global_friends_leaderboard` (the player and the friends, for friendly fights), `daily_leaderboard` empty, `prize_inbox`. Each row has `rank`. |
| 76, 77, 78 | `pvpLeaderboardWinAPI/pvp_leaderboard_win`, `pvpLeaderboardGiveupAPI/pvp_leaderboard_lose`, `.../pvp_leaderboard_giveup` | Ends the friendly fight; a win pays Bits, then the answer also has `update_player_info` 1 and the account in `result`. Answer: as 75. |
| 79, 80 | `pvpCollectAllPrizesAPI/collect_all_prizes`, `pvpCollectPrizeAPI/collect_prize` | Takes every prize, or the prizes of the mark `prize_id` belongs to. Answer: `collected_prizes` (status 2), `update_player_info` 1 and the account in `result`. |

The bundle gets the arena quest (type 18, `min_level` and `has_leagues` 0, so no league table is needed), its text area and the `pvp_*` settings (free hourly refresh, prizes kept 14 days, friendly fights free).

The matching rules, league tables and season prizes of the original arena are not known; the ones here were made for this server.
