# Story scenes and battle pictures

As elsewhere in these pages, the labels in capitals say [how sure we are](../README.md#how-sure-we-are). The patcher corrects the scenes when it makes the app.

## Story scenes

The `event_skit_id` of a quest (see [Tables](tables.md)) names an archive `pro_%04d` inside the
app with two files: a layout (`.AGS`) and its pictures (`.RHG`).

- Fifteen event quests play a scene. In the global client the texts of seven are in English and those
  of the other eight are still in **Japanese** (CONFIRMED).
- The texts are **pictures**, not strings, so no text table can translate them (CONFIRMED).
- The client draws a scene around the **middle** of the screen. The eight Japanese ones count positions
  from the **top left corner** instead (an area of 640 × 600) and lack the object the client uses to
  find the edges of a scene. That is why they appear shifted and cut off (CONFIRMED: moving every
  position by half that size and adding the object shows them whole).
- Every page of a scene ends with two black bars, plain areas of 650 × 256 above and below it. On screens
  taller than about 1112 units (for 640 of width) they end before the edge and what is behind shows
  (CONFIRMED: making them longer fixes it).

## Battle pictures

In battle a creature is drawn from `enemy_%04d.png`, named after the image number of its card. When the
file is missing the client draws `enemy_9999.png`, a blue shape (CONFIRMED). Cards a player can own do not
all have one among the files examined, which shows in arena fights.
