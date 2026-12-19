# Pending work

Of most use right now:

1. **Play and report** the parts marked "automatic tests only" in [status.md](status.md). No code needed.
2. **A tool that prepares `game-files`** from the player's own copy ([game-files.md](game-files.md)).
3. **Try the 64-bit app** on other phones and report how it goes.
4. **Runes** and the smaller gaps.

Parts of the game the server does not handle yet, for anyone who wants to pick one up. Each entry says
what is known and where to start. Read [porting-guide.md](porting-guide.md) first; the call shapes are in
[protocol.md](protocol.md).

## Runes

Extra pieces equipped on a creature card (up to five), each adding attack, defense, hit points and
support. Nobody remembers exactly how they played, so they were left out. Known so far:

- They are cards of type 8 with level cap 1 that the original card table does not have; they must be
  added (as `tables/override/card.tbl` does for other cards). Their portraits are already in the client
  app; the menu icons and the known variants, ranges and sources are in the private game files, under
  `game-files/pending/runes/` (`NOTES.md` explains everything found).
- Settings the game reads: `enable_digimon_runes`, `evolve_equipped_runes`, `autoselect_runes_enabled`
  (0 when missing, which keeps runes hidden).
- A table `card_rune_stats` (per rarity: stat ranges and evolution price) that the original data lacks.
- Call 102 `runeAttachAPI` (`card_id`, `rune_id`: owned card ids; `position` 1 to 5) and call 103
  `runeDestroyAPI` (`card_id`, `position`), both answering `S60001` with the whole account in
  `result.result`, like a login.
- On a card, equipped runes are an object keyed by position, `"runes": {"1": {...the rune's card...}}`;
  the game adds their numbers itself. Today every card is sent with `runes: []`.
- Open questions: whether removing a rune destroys it or returns it, what evolving a creature does to
  its runes, how runes are obtained (egg and arena prize odds), and the evolution prices.

Nothing about runes has been tested on a device.

## The 64-bit app

It exists and works ([heroes-revival-app64](https://github.com/heroes-revival/heroes-revival-app64)). Open points: more phone models, long sessions, a faster start,
and a rare stop while loading. Its own README lists them.

## Smaller gaps

- **Social network friends and friend requests**: always empty lists; the matching missions stay at 0.
- **Flash and race events**: not on this server; their missions stay at 0.
- **Arena leagues, daily leaderboard and the "defeat all" prize**: the arena runs without leagues
  (`has_leagues` 0); the daily leaderboard is always empty.
- **Limit break with other materials**: only one identical card is accepted.
- **Battle difficulty and enemy skills**: not in the settings (drops, exp, Bits and first clear
  rewards are, under `battles`). They come from the game tables, so they can be changed with a table
  in `game-files/tables/override` (see docs/game-files.md), with no checking beyond the server's own
  table reading.
- **Drop odds**: the game rolls drops itself; the server knows whether a drop is possible but not
  the exact odds behind the chance numbers.
- **Real money and VIP shop tabs**: hidden; the game is played with the premium currency only.
