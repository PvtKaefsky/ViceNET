package main

// Firearms that gamedata\runtime\items has no line for. Without a name ViceNet never took one for a gun (isGunHash). The
// names are the game's own, from its item list (1.0.2.1). A line in the runtime data always comes first.
var moreGuns = map[uint32]string{
	0x1CDD313E: "Hillinger Heathen",       // autorifle_bullpup_default
	0x1FEF3CBD: "Hauners H-AT",            // launched_rpg_default
	0x218CBD7D: "Girardi Verro",           // shotgun_semiauto_short
	0x241C85A2: "Wortham W-10",            // smg_micro_default
	0x29EB8AE0: "Fairview Kalinga .50",    // pistol_fiftycal_default
	0x2E40179C: "Girardi AZ1200",          // shotgun_semiauto_default
	0x2F824957: "Fairview FF-SR",          // sniper_service_default
	0x3A7F4DE1: "Shrewsbury Drifter",      // shotgun_sbs_default
	0x3B209582: "Deever Tech DSG",         // smg_tactical_default
	0x3DB03763: "Shrewsbury SM-69",        // sniper_hunter_default
	0x40C2BFB8: "Wortham WCR1",            // revolver_compact_default
	0x42A2194A: "Schlamm DW-9",            // smg_combatpdw_default
	0x58A6DAA2: "Klose K17 MCD",           // pistol_polymer_auto
	0x5DDF8E20: "Hauners H-AT",            // launched_rpg_homing
	0x62315124: "Kozlov KVGA-12",          // shotgun_auto_default
	0x63900E61: "Duke Mustang .357",       // revolver_magnum_default
	0x6EE185AC: "Mason & Keen Longshot",   // shotgun_double_default
	0x7115D13A: "Deever Tech GLR40",       // launched_grenade_default
	0x73C0E6BD: "Fortune & Son Gorse 425", // shotgun_pumpaction_short
	0x77080F3E: "Wortham W-14",            // tacrifle_hunting_default
	0x78F78BAD: "AdB PD-90",               // smg_assault_default
	0x796A1F2A: "Hawk & Little Morgan",    // revolver_long_default
	0x817F229B: "Zhang Wu Type 9",         // smg_machine_default
	0x8A47693C: "Goodwin Comshot 12",      // shotgun_assault_default
	0x9A605B86: "Hillinger Boomer",        // launched_compactgl_default
	0x9B877501: "Vom Feuer VF5",           // smg_compact_default
	0x9FCAD864: "Schlamm DRX",             // pistol_tactical_default
	0xA0F6D6A7: "Scorpio Nipper .38",      // pistol_civilian_default
	0xA4C51AAE: "Girardi Super400",        // shotgun_combat_default
	0xA96D4140: "Scorpio Akulus",          // revolver_heavy_default
	0xACBF3E81: "Hillinger M306",          // tacrifle_marksman_default
	0xB371B958: "Vom Feuer VF-G1",         // autorifle_special_default
	0xB46F4EFE: "Girardi ES18",            // pistol_military_burst
	0xC4E9D4ED: "Shrewsbury SMS-01",       // sniper_hunter_adv
	0xCF339C0D: "Hillinger M306 TMR",      // tacrifle_marksman_adv
	0xD1882243: "AdB M350",                // heavy_combatmg_default
	0xD20C3144: "AdB FRA",                 // autorifle_battle_default
	0xDD26FA33: "Mason & Keen Shortstraw", // shotgun_double_short
	0xF2FB85F4: "Goodwin LMG 6",           // heavy_gpmg_default
	0xF6F083A9: "Fairview FF-50",          // sniper_heavy_default
}

// Weapons that aren't firearms and that gamedata\runtime\items has no line for either: melee, thrown and special ones.
// Without a name a hand-over wrote "gun 027df103" in the receiver's memory. Marked melee so isGunHash never takes one
// for a gun (the stun gun and the flare gun shoot, but aren't guns to anybody here).
var moreArms = map[uint32]string{
	0x027DF103: "Sledgehammer",   // melee_sledgehammer_01a
	0x1F1A340C: "Fillet Knife",   // melee_knife_fillet
	0x25DCBACC: "Pool Cue",       // melee_poolcue_default
	0x25EAE03C: "Sticky Bomb",    // thrown_bomb_default
	0x29E48687: "Baseball Bat",   // melee_bat_default
	0x2ADA4BA0: "Pipe Wrench",    // melee_wrench_01b
	0x2EDAFB4B: "Pipe",           // melee_pipe_01a
	0x304358ED: "Baton",          // melee_baton_default
	0x3BB4EDF6: "Claw Hammer",    // melee_hammerlady_01
	0x3DEF9F33: "Switchblade",    // melee_knife_switchblade
	0x517AB3F0: "Molotov",        // thrown_molotov_default
	0x82ACE2D4: "Flash Grenade",  // thrown_flashbang_default
	0x9C7767FE: "Arras Bullhead", // launched_speargun_default
	0xC24E18BF: "Frag Grenade",   // thrown_grenade_default
	0xCECD88AB: "Arras Flasher",  // special_flaregun_default
	0xF591E1D5: "Coil Shocker",   // special_stungun_default
	0xFB1F3128: "Shovel",         // melee_shovel_01a
}

func addMoreGuns() {
	for h, n := range moreGuns {
		if rtWeapons[h] == "" {
			rtWeapons[h] = n
		}
	}
	for h, n := range moreArms {
		if rtWeapons[h] == "" {
			rtWeapons[h], rtMelee[h] = n, true
		}
	}
}
