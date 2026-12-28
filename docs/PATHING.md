# Walking and boats (2.3.9)

From the pathing and boat pack. The rules are pure functions in `plugin/src/pathing.h` (tested by
`plugin/tests/pathing_test.cpp`, run by `build.sh`); the game calls are in `vicenet.cpp` (`pathTo`, `navRoute`,
`floored`, `boatFootTick`).

## On foot

- The old "route planner" natives (`0xE2890029CD45BC3A`, `0x42DF04CF8F2D2B40`) never build a navigation-mesh task: they
  push the ped straight at the spot. Only `TASK_FOLLOW_TO_OFFSET_OF_ENTITY` (task 68) and
  `TASK_FOLLOW_NAV_MESH_TO_COORD` (task 64) go round walls and cars.
- Every walk that used the push (companions catching up, crumbs, going to a car door, walks to a person or a spot,
  going home) now asks `pathTo`: task 68 to follow a person, task 64 to a spot. A route being walked is left alone
  (asking again makes the ped stand while the game plans); a new pace or a goal that moved far gets a new one.
- A route that fails twice falls back to the old push for 4 s.
- Nobody on the ground (ragdoll, writhing, downed; falling for up to 12 s) gets a walking order until they're up.
- Kept as pushes on purpose: the guarded vault's approach, cover spots, and the unstuck side steps.

## Boats

- You standing on a boat's deck (not at a seat), the boat under 1.5 m/s, a companion within 15 m: the game's boarding
  order (`_TASK_BOARD_VEHICLE`), two tries; then, 8 s later, put on the deck beside you (on its floor, found by rays
  down, never on your head).
- You've left a boat they still stand on: after 1.5 s the game's order to get off (`_TASK_DISEMBARK_VEHICLE`), two
  tries, then put beside you.
- ViceNet.exe: a boat, helicopter or plane ride is no road (no visitor's car is ever put on your boat ride), and
  nobody arrives by car while you're at sea (`companion/sea.go`).

## Off switch

An empty `plugins\ViceNet\pathing-off.txt` turns the routes and the boat rules off within 5 s, no restart: everything
walks as before.

## Not in this release

The pack's deck walking, holding companions to a moving hull, fence-crossing memory, door transitions, object floors
in the drop check, and `walk.log`. They change much more of the follow code; left for later.
