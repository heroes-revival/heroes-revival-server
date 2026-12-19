# Account editor (trainer)

Start strong, skip the grind or just try every card. The trainer is a page inside `play`; there is
nothing else to install, and it is free to use as much as you like.

## Using it

1. Play the tutorial to the end. Cards can only be added after it, because the tutorial gives the first team.
2. Close the game on the phone or emulator. Leave `play` open.
3. In the browser **of the computer that runs `play`**, open the address in the line "Account editor" of
   its window, normally <http://127.0.0.1:18080/editor/>.
4. Change what you want and press **Save**.
5. Open the game again. What you added is there.

## Phones that play without a computer

The trainer stays on the computer. Make your account there, then
[put it inside the app](your-save.md#taking-your-progress-to-the-app-without-a-computer).

## What it changes

| What | Limits |
|---|---|
| Name | 1 to 12 characters |
| Level | From 1 to the highest level of the game. The experience starts at the beginning of that level and the energy is filled |
| Bits, premium currency, friend points | 0 to 99,999,999 |
| Energy | Fills it |
| Box size | Up to `economy.max_box_slots` (normally 1010). It grows by itself when the cards added do not fit |
| Cards | Any card that has its pictures in the game files, at any level up to its highest, in as many copies as fit |
| Items | 0 to 999 of each |

## Good to know

- **Search by the name the game uses.** Some creatures have another name in this game than in the
  English cartoon, usually the Japanese one. The card number works too (`play catalog` lists them all).
- **Every change keeps a backup** of the account as it was, in `save/backups`. To go back, see
  [your-save.md](your-save.md). Only the last 10 backups are kept.
- A change that is not possible is refused with the reason, and then nothing at all is changed.
- It only adds cards. To remove one, sell it in the game.
- The page answers only on the computer that runs `play`: nobody else on your network can open it.

Prefer a gentler push? The same folder's `config.jsonc` has multipliers for Bits and experience, gifts,
shop prices, egg odds and more: see [configuration.md](configuration.md).
