package main

import (
	"encoding/json"
	"strconv"
)

// Weapon actions (2.0.20), through the game's own script commands VIper documents:
//   - FireWarningShots: a few shots into the air (SET_PED_SHOOTS_AT_COORD) to scare people off;
//   - DropYourGun: drop the gun in your hands (DROP_PED_WEAPON): surrendering, backing down, "put it down!";
//   - the player handing an NPC their gun now really takes it out of the player's inventory
//     (REMOVE_WEAPON_FROM_PED, after the player's hands are emptied).

func weaponActions() []*ActionDef {
	return []*ActionDef{
		{Name: "FireWarningShots", Category: "Fear & fight", DefaultOn: true,
			Description: "Fire a few warning shots into the air to scare someone off or break something up (only with a gun in your hands).",
			Effect:      "shoots into the air above them for ~2 s", When: "holding a gun, on foot",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return p.Armed && p.Wpn != 0 && !p.Veh && !n.Police },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				act("shoot_air", n, "", "")
				return n.Name + " fired warning shots into the air"
			}},
		{Name: "DropYourGun", Category: "Fear & fight", DefaultOn: true,
			// (2.5.8) also a gun that is put away (drawn and dropped), and the reply says what went down
			Description: "Drop your weapon on the ground: the one in your hands, or your gun if it's put away. When you're surrendering, backing down, told to put it down, or asked to drop it.",
			Effect:      "the weapon goes on the ground (the game's own drop); it's no longer yours", When: "on foot, with a weapon on you",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Veh && (p.Armed || hasGameWeapon(n)) },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				act("drop_held", n, "", "") // onDropped: their record
				return n.Name + " dropped their weapon"
			}},
		{Name: "HolsterWeapon", Category: "Fear & fight", DefaultOn: true,
			Description: "Put away whatever weapon is in your hands (holster it): calming things down, told to put it away, the danger is over.",
			Effect:      "the weapon in hand is put away (the game's own stow); they still have it", When: "holding a weapon, not fighting",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return p.Armed && !p.Combat },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				act("holster_weapon", n, "", "")
				return n.Name + " put their weapon away"
			}},
		{Name: "DrawWeapon", Category: "Fear & fight", DefaultOn: true, Params: `{"weapon": "optional: which of your guns, by name"}`,
			Description: "Pull out your gun and keep it in your hands (getting ready for trouble, told to have it out). Only a gun you really have on you; it stays out until you put it away.",
			Effect:      "their gun is drawn (the game's normal draw) and stays in hand", When: "on foot, with a gun on them, not holding it already",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return onFoot(p) && !p.Armed && hasGameWeapon(n)
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				arg := ""
				if h := gunTheyHave(n, prm["weapon"]); h != 0 {
					arg = strconv.FormatUint(uint64(h), 10)
				}
				act("draw_weapon", n, "", arg)
				return n.Name + " pulled out their gun"
			}},
	}
}

// onDropped (2.5.8): {"t":"dropped","id":..,"hash":..,"ok":..,"why":..} after DropYourGun: the gun on the ground isn't
// theirs any more (not given back on their next spawn, not on their record as carried).
func onDropped(line []byte) {
	var m struct {
		ID   string `json:"id"`
		Hash int64  `json:"hash"`
		OK   bool   `json:"ok"`
		Why  string `json:"why"`
	}
	if json.Unmarshal(line, &m) != nil || m.ID == "" {
		return
	}
	n := npcSnapshot(m.ID)
	if n.Key == "" {
		return
	}
	if !m.OK {
		docWrite("action", n.Name+" didn't drop a weapon: "+m.Why)
		return
	}
	h := uint32(m.Hash)
	forgetGiven(n.Key, h)
	gunGone(n.Key, weaponName(h))
	docWrite("action", n.Name+" dropped "+firstNonEmpty(weaponName(h), "their weapon")+" on the ground")
}

func init() { actionDefs = append(actionDefs, weaponActions()...) }
