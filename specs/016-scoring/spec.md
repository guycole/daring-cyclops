# Session scoring

**Status** Session scoring, lifetime profiles, rank eligibility, Honor Roll and Chronicles are implemented.

## Player scenario

A Cadet launches a torpedo that starts a nova chain. The ship is lost
before the next generation detonates. The server still credits the Cadet
and the original team for each enemy hit and charges them for friendly
fire and destroyed stars.

## Awards and penalties

Defaults come from `scoring` in the [balance file](../../config/cyclops.example.yaml).
Damage rates are in tenths of a point per damage unit. Destruction values
are additional whole points.

| Target | Damage rate (tenths) | Destruction (points) |
| --- | ---: | ---: |
| Enemy ship | +1 | +500 |
| Enemy starbase | +1 | +1,000 |
| Acheron | +1 | +500 |
| Friendly ship | −1 | −500 |
| Friendly starbase | −1 | −1,000 |
| Own ship | 0 | 0 |
| Star | 0 | −50 |
| Planet of any allegiance | 0 | −100 |

- **FR-001** Award 100 points for a successful capture. Award 50, 100,
  150, 200 and 500 for successive [BUILD levels](../012-planet-capture/spec.md),
  including conversion. Conversion pays the final award once. A completed
  base earns 1,000 construction points in total.
- **FR-002** Score only damage actually applied after defenses and immunity.
  Count ship hull and subsystem damage once, excluding shield energy
  expenditure. For bases count shield points actually removed. Cap lethal
  damage at remaining durability. Each contributor keeps their damage
  points. Only the source of the killing blow receives the destruction
  adjustment, even when damage and destruction occur in one event.
- **FR-003** Award no points for mine destruction, gate damage, device
  discovery, scans, docking, towing or resource transfers. A mine's
  consequences can still score under FR-005.

## Attribution and totals

- **FR-004** Maintain signed session totals by category for each player,
  each side and the Acheron. Apply each player's adjusted delta once to
  that player and their side. Treat both sides as enemies of the Acheron.
  Keep NPC points separate from team scores across NPC replacements.
  Apply identical rules to humans and automated players. Preserve scores
  through ship loss, respawn and reconnect. Negative totals are valid.
- **FR-005** Record the deploying player and side on each mine. Contact
  detonation credits the deployer. A direct torpedo detonation credits
  the shooter. Carry the initiating source through every subsequent
  [mine and nova generation](../011-combat-weapons/spec.md), including
  mines belonging to others. Use the first successful trigger in session
  event order. Later triggers cannot replace it or duplicate points.
  Environmental events without a responsible player grant no personal
  points. Never infer responsibility from the current occupant of a slot.
- **FR-006** Apply `trainer_score_percent` (50%) to each positive Cadet
  award before combining it with penalties. Charge all penalties in full.
  Keep signed integer tenths and carry fractional credit forward per scorer
  using fixed-point arithmetic. For example, two one-unit enemy hits by
  a Cadet together earn one tenth. Post the same credited tenths to the
  team. Preserve the initiating player's scoring modifier on delayed events.
- **FR-007** Score each resolved effect once, including during simultaneous
  kills, command retries and repeated event delivery. Keep sessions isolated.
  Use the server's event order for replay. Use [session conquest rules](../002-game-session/spec.md)
  for victory regardless of score. A draw preserves all individual,
  team and Acheron totals, including awards and penalties from the final
  tick. Retain cumulative points and ranks earned through that tick.

## Promotions

- **FR-008** Start new players at Cadet. After each personal score change,
  immediately promote the player to the highest rank newly earned by
  their cumulative points. Compare integer tenths against ten times the
  whole-point thresholds in `scoring.promotion_points`. Defaults are
  Lieutenant at 10,000, Captain at 100,000 and Admiral at 500,000.
  Penalties reduce points but never reduce earned rank.
- **FR-009** Apply the existing modifier to the award that earns promotion.
  Use the new rank for subsequent actions, preserving FR-006 attribution
  for events already in flight. A promoted Cadet earns full credit for
  new actions even while commanding the same Trainer.
- **FR-010** Promotion leaves the current ship, equipment, damage and
  pending commands unchanged. Check the earned rank at the next legal
  [ACTIVATE](../002-game-session/spec.md) under session FR-023. All
  lobby, respawn, ship availability and Flagship limits still apply.

## Acceptance checks

1. Two non-Cadets deal 40 and 60 hull damage to an enemy with 100 hull
   remaining. The final hit had 200 potential damage. Verify +4 and +506
   respectively and +510 for their team. Replay the final event with no
   change. Repeat against a friendly ship for −4 and −506.
2. Destroy a starbase with 50 shield points remaining. Verify +1,005 for
   an enemy base or −1,005 for a friendly one. Self-destruction alone
   gives zero. Killing the Acheron adds 500 plus applicable damage credit.
3. Capture and complete all five BUILDs as a Cadet. Verify +550. Destroy
   a star and a planet and verify +400 remains. Two subsequent one-unit
   enemy hits bring both personal and team scores to 400.1.
4. Trigger three stellar destructions, one enemy kill, one friendly kill
   and one planet destruction in one chain. Verify −250 before damage
   credit for a non-Cadet. Verify the same attribution after ship loss.
5. Trigger another player's mine by contact, then in a separate game by
   torpedo. Verify deployer and shooter attribution respectively. Cascade
   into a third player's mine and verify the original source persists.
   Repeat with overlapping triggers and verify each destruction scores once.
6. Override only the enemy ship destruction award. Verify the friendly
   penalty, NPC destruction award and damage rates remain unchanged.
7. Start a Cadet at 9,950 cumulative points. Capture a planet for 50
   credited points. Verify immediate promotion to Lieutenant at 10,000
   and an unchanged Trainer. A new level-one BUILD earns 50 points.
   A subsequent 100-point penalty leaves 9,950 points and Lieutenant rank.
   Verify Scout eligibility at the next legal ACTIVATE.
8. Verify no promotion one tenth below each threshold and promotion at
   equality. Override the thresholds to 10, 20 and 30. A single 50-point
   credited award from zero grants Admiral rank without changing ships
   or bypassing the one-Flagship limit.

## Persistent player records

Keep live sessions, command queues and current-game scores in memory.
Persist lifetime profiles, personal bests, historical high scores and
completed-game statistics in flat files on the Docker host. These records
must survive process restarts and container replacement without a database.
Keep them separate from the image and container writable layer.

### Honor Roll and Chronicles

- **FR-011** Rank humans and automated players together by highest
  completed single-game score per side. Keep one entry per exact username
  per side. Show the top `leaderboard.entries_per_team` (default 10,
  positive integer) in descending score order, leading with the side
  whose best score is higher. Exclude the Acheron. Show the all-time
  high score and record holder on lobby entry.
- **FR-012** Keep the declared controller type with each qualifying
  score. Display `[BOT]` beside automated entries and expose the type
  separately in typed results. A later login cannot relabel a past score.
  Controller type changes neither scoring nor eligibility.
- **FR-013** Save profiles in `persistence.players_file` (default
  `/data/players.json`). Include first and last login, personal bests per
  side with date and controller type, games played, wins, losses and draws.
  Track ships commissioned and lost, enemy and friendly ships destroyed,
  Acherons destroyed, starbases destroyed, planets captured and starbases
  built per game and over the player's lifetime. Derive the Honor Roll
  and all-time record from profiles without a separate leaderboard file.
- **FR-014** Append one JSON line per completed game to
  `persistence.chronicles_file` (default `/data/chronicles.jsonl`).
  Include session ID, start and end times, outcome, side scores and ship
  counts, highest scorer, and per-player scores, ranks and statistics.
  Show CHRONICLES newest first. Retrying finalization must not duplicate
  a game or reapply points already credited during play.
- **FR-015** On graceful [server shutdown](../002-game-session/spec.md#game-duration-and-server-shutdown),
  retain points and earned ranks. Record interrupted active games in
  CHRONICLES as interrupted, separately from completed games. Exclude
  them from Honor Roll qualification and win, loss and draw counts.
  Do not create game records for waiting lobbies.

**Acceptance check** Finish games with a human and a bot on the same side.
Give the bot scores of 600 and 400. Verify a single marked entry at 600,
even after a human login under that username. Verify an independent best
on the opposite side. Recreate the container with the same host directory
and verify both boards, the record holder and newest-first game history.
Repeat finalization and verify the same totals and record count.

### File handling

- Store a format version and one record per stable player identity with
  signed cumulative points in tenths, fractional scoring credit and highest
  earned rank. A penalty can leave an Admiral below the promotion threshold.
  Never reconstruct rank from the current balance alone.
- Use the exact client-supplied [username](../002-game-session/spec.md#assumptions)
  as the profile key for humans and automated players. Returning with that
  username loads the same lifetime score and earned rank without a password
  or ownership check. Anyone claiming the name can use that profile.
  Verify that `Viper` and `viper` have separate profiles and that returning
  as `Viper` in a new game retains rank but starts a fresh session score.
- Use a Go interface for profile storage. A single server process owns
  the file and serializes updates across sessions. Save score and rank
  together after each scoring change. Write and sync a temporary file in
  the same directory, then atomically replace the previous file. Surface
  write failures and preserve the last valid snapshot. Never silently
  reset profiles on a read error or unsupported format.
- For [Docker](../007-docker-deployment/spec.md), bind-mount a host data
  directory such as `./data` at `/data` with write access for UID 65532.
  Keep the container root read-only. Mount the directory
  so atomic replacement works. Keep player data outside the image and
  source control.
- For backup or restore, stop the sole writer, copy or replace the profile
  and Chronicles files together, verify permissions and restart. Verify that recreating the container
  restores cumulative points and earned rank while starting with no live
  sessions. Test interrupted writes and concurrent updates from two games.

## Session combat runtime

GetCombatScores is an additive read of a session's player and team
combat totals. It displays signed integer tenths. Score records are
keyed by the exact username in that session and survive that player's
departure or respawn as long as the session remains in memory.

Attribution is captured at phaser fire, each actual torpedo launch,
and mine deployment. Torpedo impact captures the shooter for any
resulting chain. Mine contact uses the mine deployer. Score only
applied ship hull and subsystem damage and applied starbase shield
loss. Ship shield loss, mine destruction and gate damage award no
direct points. Promotions use lifetime totals, and activation reads
the saved rank. Chronicle finalization uses a pending record in the
profile snapshot before publishing the JSON line, so restart recovery
can complete a write without reapplying game statistics. Abandoned
games are completed records and may qualify for the Honor Roll.
Interrupted games preserve points and lifetime combat statistics but
do not qualify for the Honor Roll or count as wins, losses or draws.
