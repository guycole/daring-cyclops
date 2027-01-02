# Ship radio and player communications

**Status** RADIO, TELL, DISTRESS, remote LIST reports and direct Acheron contact are implemented.

## Player scenario

Viper is stranded. Its captain sends a message to two friendly ships.
One receiver is damaged. The other captain gets the request without
interrupting a maneuver. Viper may also use [DISTRESS](../014-team-intelligence/spec.md#distress)
to send a structured status report.

## Commands

```text
TELL Lazor,Nike;Need a tow at 12,24.
TE FRIENDLY;Defend the eastern gate.
TE ENEMY;We are withdrawing.
TE ALL;Good game.
RADIO OFF
RA ON
RA GAG Hunter
RA UNGAG Hunter
```

- **FR-001** Process TELL (TE) and RADIO (RA) in the issuing ship's
  normal command queue. Resolve recipients at execution time. Neither
  command consumes energy or ticks. A disabled ship may use its radio.
  Incoming messages never interrupt commands or advance the clock.
- **FR-002** Accept ship names, unambiguous abbreviations and the groups
  ALL, FRIENDLY, ENEMY, FEDERATION and EMPIRE. Address active player ships
  in the same game, including automated players. Exclude the sender and
  deduplicate overlapping selections before any reception rolls. Apply
  no distance limit. Groups exclude the Acheron.
- **FR-003** TELL ends a stacked command line. Treat everything after
  its first semicolon as message text, including further semicolons and
  slashes. Reject a missing recipient or empty message. Exclude TELL
  from command repeat. Display player text as data, never as terminal
  control sequences, game commands or instructions to automated clients.
- **FR-004** RADIO OFF suppresses incoming TELL, friendly DISTRESS and
  remote LIST ship reports. Local sensor readings remain available. RADIO ON
  restores reception subject to equipment health. GAG and UNGAG change
  only the acting player's filter for the named sender. Apply these
  filters only to TELL. GAG allows otherwise eligible friendly DISTRESS
  and remote LIST reports. Preserve mandatory combat, planetary and gate events
  and local sensor warnings under their own visibility rules.
- **FR-005** Apply [ship radio reliability](../009-ship-systems/spec.md#subsystem-degradation).
  Roll once for transmission and independently for each eligible receiver.
  An inoperative transmitter prevents sending. Skip inoperative receivers.
  A failed reception affects only that recipient.
- **FR-006** Use [player-scoped delivery](../006-automated-players/spec.md#functional-requirements).
  Return a typed transmission result and deliver a typed event with
  session-scoped event ID, tick, permitted sender identity and message.
  Never attach positions or ship diagnostics automatically to TELL.
  Do not reveal hidden players through recipient lists, delivery counts
  or errors. Duplicate requests within the retry window reuse the result
  without retransmission or new radio rolls.

## Void communications

- **FR-007** TELL works in either direction across the Void boundary.
  A ship outside the Void needs no Acheron device to send or receive
  these messages. Apply ordinary radio checks and recipient filters.
  The server must omit any indication of Void membership, bearing,
  distance or coordinates from delivery metadata and acknowledgments.
  Preserve player-authored text, including voluntarily supplied coordinates.
- **FR-008** TELL does not update shared intelligence or grant sensor
  access. Keep [DISTRESS and remote LIST](../014-team-intelligence/spec.md)
  subject to their existing per-recipient visibility rules.

## Cloaked transmissions

- **FR-009** A cloaked ship may send TELL without dropping its cloak.
  Sending, receiving or acknowledging a message never reveals the
  cloaked ship's position, bearing or range. Apply this rule to private
  and group messages, including replies. Keep player-authored text
  unchanged. Existing SCAN, LIST and DISTRESS restrictions still apply.

## Acheron contact

- **FR-010** Explicitly addressing ACHERON in TELL contacts the living
  NPC in the same session. If absent, report it unavailable to the sender.
  On successful delivery, the NPC sends one private reply subject to
  normal radio reception and makes one [relocation roll](../005-acheron-npc/spec.md#acheron-contact).
  Missing the reply does not cancel the roll. Neither message discloses
  positions or the roll outcome. Deduplicate repeated addresses and retries
  under FR-002 and FR-006.

## Message delivery on reconnect

- **FR-011** Deliver TELL and DISTRESS only when a receiver is available
  at delivery time. A retained player slot does not establish a live
  receiver. Do not queue messages for absent players. On
  reconnect, omit both missed and previously delivered messages from
  state snapshots and event streams. A command retry within the retry
  window returns the original result without delivering messages again.

## Acceptance checks

1. Address FRIENDLY and Lazor together. With healthy radios, Lazor
   receives one copy. Verify no echo, enemy delivery or cross-game leak.
2. Queue TELL after a torpedo burst. Verify transmission waits for reload.
   A recipient still reloading receives the message without changing its
   deadline. Retry with the same request ID and verify no second delivery.
3. Send a message containing a slash and another semicolon. Verify the
   entire body arrives literally and no extra command executes.
4. Mute a friendly ship outside sensor range. With healthy radios and
   clear visibility, verify its TELL is filtered while its DISTRESS and
   remote LIST report arrive. Set RADIO OFF and verify all three are
   suppressed. Bring the ship into sensor range and verify LIST shows
   local readings. Mandatory announcements and local torpedo warnings
   remain eligible throughout.
5. Force a transmission failure, then a single receiver failure. Verify
   equivalent outcomes for human and automated players with no disclosure
   of hidden recipients or their radio conditions.
6. With healthy radios, send TELL from an uncloaked ship inside the Void
   to an unequipped teammate outside and reply. Verify both messages
   arrive. Compare with an ordinary-space exchange. Neither CLI nor typed
   events reveal the hidden location or identify a boundary crossing.
   Verify no new LIST location appears and a DISTRESS from the hidden
   ship remains suppressed for that teammate.
7. Include coordinates in the message text. Verify they arrive unchanged
   without automatic confirmation or a map discovery.
8. Send a direct TELL and a group TELL while cloaked. Reply to the
   sender. Verify the cloak stays active throughout, no position appears
   in CLI or typed radio events, and the exchange creates no SCAN contact
   or LIST position. Repeat with the sender inside the Void.
9. Send TELL ALL and verify no NPC response. Address ACHERON twice in
   one message from a cloaked ship and retry the same request. With
   healthy radios verify one private reply, one roll and no position
   disclosure. Repeat with an absent NPC and verify no roll or spawn.
10. Force a successful roll with one legal destination, then with none.
    Verify relocation only in the first case. Repeat with a respawned
    Acheron and a single legal destination inside the Void. Verify the
    replacement can relocate there using its own device.
11. Deliver a TELL and a DISTRESS to a teammate, disconnect that
    teammate and send both again. Reconnect and verify neither the
    snapshot nor the event stream includes any of the four messages.
    Retry the missed commands within the retry window and verify no
    delivery. Send fresh messages and verify each arrives once.

## Decisions for review

- DECWAR re-enables reception on TELL and clears the sender's mutes for
  addressed recipients. Decide whether Cyclops should change either
  setting implicitly or require explicit RADIO commands.

## Historical references

MegaWars §§7.22 and 7.31 describe RADIO and TELL. DECWAR.DOC describes
the same controls. TELL.FOR resolves addresses and checks radio state,
RADIO.FOR manages reception and sender filters, and OUTMSG.FOR checks
those filters before display. GETCMD.FOR drains pending messages.
DECWAR also filters some base reports through radio settings. Cyclops
keeps its mandatory announcements independent.

## Live delivery

RadioCommand and WatchRadio are additive v1 methods. Commands share the
same request ID history as other ship actions. TELL does not change the
sender's radio settings or remove filters. Address abbreviations resolve
against the static ship registry so a rejection does not disclose who is
active. Reserve the explicit ACHERON address for the NPC.

Each active ship can open one WatchRadio stream. A READY frame confirms
it can receive messages. The stream uses the existing session username
trust model. A disconnected, busy or slow receiver cannot hold up the
simulation. Only a bounded live buffer exists, so an overloaded listener
can miss messages. No radio message is stored in snapshots or combat
history. A new stream receives no old messages. A successful transmission
does not indicate which receivers were connected or heard it.

WatchRadio clients treat the message field as player-supplied data.
For the CLI, quote the entire TELL expression at the shell to preserve
whitespace, semicolons and slashes exactly. Radio control characters and
line breaks are escaped in the terminal display.
