# Native event coverage

Generated for ViceNet 2.2.29 from `plugin/src/vicenet.cpp` (GTA VI 1.0.2.1, VISE 0.9.7). **Honest status:** nothing below has a recorded, dedicated in-game detection test; "in use" means ViceNet calls it every session and its results show up in the session logs (snapshot fields, events). Each native is guarded by `nativeOk()` (missing or faulting natives are switched off for the session and logged).

Status words: **in use** (implemented, its data reaches the logs, no dedicated test) · **not in ViceNet** (listed by the spec, not called) · **research** (no verified hash/arguments for this build).

## Natives the spec asked about

| Native | Hash in the spec | In ViceNet's source | Status | Feeds |
|---|---|---|---|---|
| GET_PLAYER_PED | `0x2DFE46C8D8A0DAA1` | — | not in ViceNet | — |
| GET_ENTITY_COORDS | `0x6C660BB25792A0F9` | hash present · ENTITY::GET_ENTITY_COORDS | in use | positions in every snapshot; places, distances, activity recognition |
| GET_ENTITY_MODEL | `0x6DEF2C9A2589560C` | hash present · ENTITY::GET_ENTITY_MODEL | in use | — |
| GET_ENTITY_SPEED | `0x5ACC207E04945AEF` | ENTITY::GET_ENTITY_SPEED | in use | snapshot speed; player_movement events; transport recognition |
| IS_CONTROL_JUST_PRESSED | `0xE224B6D0A7FBE8EF` | hash present | in use | — |
| GET_CURRENT_PED_WEAPON | `0x465FE2ABC5781BB4` | hash present | in use | snapshot wpn; player_weapon events; suspected_robbery evidence |
| GET_CURRENT_PED_WEAPON_ENTITY_INDEX | `0x650F4A03C4C6F56C` | — | research | — |
| IS_PED_SHOOTING | `0x32F80E5ECB9E97D7` | PED::IS_PED_SHOOTING | in use | snapshot shooting; gunfire events |
| IS_PLAYER_FREE_AIMING | `0xB41E31626C906982` | PLAYER::IS_PLAYER_FREE_AIMING | in use | snapshot aim; weapon_threat; robbery evidence |
| IS_PLAYER_FREE_AIMING_AT_ENTITY | `0x978EC2DA73983EE3` | — | not in ViceNet | — |
| IS_PED_RELOADING | `0x739BA6AEDB4EFF39` | — | not in ViceNet | — |
| IS_PED_PERFORMING_MELEE_ACTION | `0x0667F0282335E6E2` | — | not in ViceNet | — |
| GET_ENTITY_HEALTH | `0x158C3F087DC97878` | hash present · ENTITY::GET_ENTITY_HEALTH | in use | snapshot hp; player_hurt; "ate or drank" inference |
| IS_PED_FLEEING | `0xC7E07B7D44331FF4` | PED::IS_PED_FLEEING | in use | ped flee flag; robbery evidence |
| HAS_ENTITY_CLEAR_LOS_TO_ENTITY | `0xD2DC5E5303200848` | hash present · ENTITY::HAS_ENTITY_CLEAR_LOS_TO_ENTITY | in use | witness checks (asi) |
| IS_PED_RUNNING_MOBILE_PHONE_TASK | `0x7D0DA88AD501AD08` | hash present · PED::IS_PED_RUNNING_MOBILE_PHONE_TASK | in use | — |
| IS_PED_IN_ANY_VEHICLE | `0xE2DA35F466854298` | PED::IS_PED_IN_ANY_VEHICLE | in use | veh flags; entered/left vehicle events; transport |
| GET_PED_IN_VEHICLE_SEAT | `0x8F49AC9944BF22DD` | hash present | in use | — |
| IS_ENTITY_PLAYING_ANIM | `0x593B6EB7211B62A3` | — | research | — |
| HAS_ANIM_EVENT_FIRED | `0xBFA0B5F8A7AE33B7` | — | research | — |
| GET_PLAYER_WANTED_LEVEL | `0xF6740262543ACD06` | PLAYER::GET_PLAYER_WANTED_LEVEL | in use | snapshot wanted; wanted_level_changed |

Not implemented, by choice: the interaction button (ViceNet reads IS_CONTROL_JUST_PRESSED for its own keys, but which control id is the game's interaction action in this build isn't verified, and a press alone proves nothing), native event queues (GET_NUMBER_OF_EVENTS…), inventory reads, scenario-point queries, parking-space data, GET_POSITION_BY_SIDE_OF_ROAD, GET_MODEL_DIMENSIONS, IS_POSITION_OCCUPIED. None has a hash and argument list verified for this build, and the rule is: no undocumented native is assumed to work. So there is no `player_interaction_attempted` event, purchases are not detected from inventory, and scenario spots are learned by watching who uses them (`p.scnt` in the snapshot).

## Event coverage (player actions → where they really come from)

| Action | Event | Source |
|---|---|---|
| Got into / out of a vehicle | player_entered_vehicle / player_left_vehicle | snapshot veh flag (IS_PED_IN_ANY_VEHICLE) |
| Started running / sprinting / stopped | player_movement | snapshot speed (GET_ENTITY_SPEED), thresholds 3.0 / 5.6 m/s |
| Went into a building / outside | player_building | snapshot interior id |
| Drew / put away / switched a weapon | player_weapon | snapshot weapon in hand (GET_CURRENT_PED_WEAPON) |
| Fired | gunfire | snapshot shooting (IS_PED_SHOOTING) |
| Aimed at someone | weapon_threat | snapshot aim target |
| Wanted level changed | wanted_level_changed / wanted_lost | snapshot wanted |
| Hurt | player_hurt | snapshot health |
| Ate or drank | player_activity "ate or drank something" | **inferred** from health rising out of a fight (not a confirmed purchase or meal) |
| Changed clothes | player_activity | story outfit hash change |
| Handed someone an item / a gun | item_handed / gun_given | the game's hand-over (PHAND) |
| Reached the GPS destination | (log) | waypoint state |
| Purchased an item / food / fuel | — | **not detected** (no verified inventory or transaction read) |
| Interaction button / opened a door / container / ATM | — | **not detected** |
| Mod-detected interaction | ext_interaction | POST /api/v1/situation/observe |

## Every native constant in ViceNet.asi

| Constant | Hash | Note |
|---|---|---|
| N_RESPONDING_THREAT | `0xBCC0D32988ADA440` | PED::IS_PED_RESPONDING_TO_THREAT (ViceHook's native DB) |
| N_NEARBY_PEDS | `0x8173B594DC070A03` |  |
| N_NEARBY_VEHS | `0x05DEF27D30079634` | GET_PED_NEARBY_VEHICLES (managed array, like the peds) |
| N_SEAT_PED | `0x8F49AC9944BF22DD` | GET_PED_IN_VEHICLE_SEAT (vehicle, seat) -> ped |
| N_INTO_VEH | `0x61E3F9C208A4F29D` |  |
| N_SHUFFLE | `0x4259BC148557FDF6` |  |
| N_IS_CTRL_JP | `0xE224B6D0A7FBE8EF` | IS_CONTROL_JUST_PRESSED |
| N_TEMP_ACTION | `0x4CC61ED63BD62311` | TASK_VEHICLE_TEMP_ACTION (driver, vehicle, action, ms) |
| N_NUM_STATIONS | `0xAF1FE2180E9DF134` | GET_NUM_UNLOCKED_RADIO_STATIONS |
| N_STATION_IDX | `0x3F95236C1750883B` | GET_PLAYER_RADIO_STATION_INDEX |
| N_DRIVE_WANDER | `0x62CC82FFB7FEBD6A` | TASK_VEHICLE_DRIVE_WANDER      // TASK_SHUFFLE_TO_NEXT_VEHICLE_SEAT |
| N_DRIVE_TO | `0x9A6288581D5D55D0` | TASK_VEHICLE_DRIVE_TO_COORD |
| N_STOP_AMBIENT_SPEECH | `0x90F124F047413F35` |  |
| N_STOP_PED_SPEAKING | `0xAADF1C2C629B28BF` |  |
| N_DISABLE_PAIN | `0x6BF04F17565BE3E1` |  |
| N_VOICE_VOLUME | `0xDBD39D942FA529E0` |  |
| N_VOICE_HASH | `0xAB0564C417F0A05F` |  |
| N_EXPLOSION | `0x27D3446F29D227B9` |  |
| N_THREAD_RESET | `0x232797B2C6C7D147` |  |
| N_THREAD_NEXT | `0x817C8283C31C04E9` |  |
| N_THREAD_HASH | `0xCA4D7C2F8DB34762` |  |
| N_TURN_TO_FACE | `0xEEACAC53A52DC2BF` | (2.0.19) its real arguments (VIper's notes): (ped, target, i32 ms, i32, f32); ViceHook's header passes six |
| N_GO_TO_ENTITY | `0x14F2E77D95F8EDBA` |  |
| N_RAISE_WANTED | `0x88C97E5E37D82C5F` |  |
| N_PERSCHAR_FROM_PED | `0xC2AFEF69CD5E1C47` |  |
| N_PERSCHAR_HASH | `0xE14D40F7F7B2B95D` |  |
| N_SPEECH_PLAYING | `0x66F840526F8D374B` |  |
| N_LAST_SPEECH | `0x897996699400483D` |  |
| N_KNOCK_OFF_PROP | `0xC99EA0B790287E95` |  |
| N_ENTER_VEHICLE | `0xB92F63573DF1AF55` |  |
| N_LAW_BEHAVIOUR | `0x0E8BD0B87E6522A1` |  |
| N_HATED_TARGETS | `0x5D642A687E7D4A9E` |  |
| N_USING_SCENARIO | `0x7F07AEBCA854B5CF` |  |
| N_GROUP_HASH | `0x9D26A0FB82422FB7` | 1.3 |
| N_STREET_AT | `0x4B3E1B3FD14BEF8D` |  |
| N_SCREEN_COORD | `0x3374F13934AF2850` |  |
| N_NEAREST_SCENARIO | `0x9991D4F1CDD40215` |  |
| N_GO_ANY_MEANS | `0x8705C177A43BB734` |  |
| N_ESCORT | `0xA0CFDBFFF0591B48` |  |
| N_VEH_FOLLOW | `0xF9D91C4903ABA560` | (2.0.32) TASK_VEHICLE_FOLLOW (driver, veh, target, speed, style, min dist, ?) |
| N_CRUISE_SPEED | `0x82CE26F7A3647B42` | (2.0.33) SET_DRIVE_TASK_CRUISE_SPEED |
| N_CLOSEST_VEH | `0xC9BAE7E4AD0BA2FC` |  |
| N_SET_COORDS | `0xF9F5FD94F97BC258` |  |
| N_PERSCHAR_OUTFIT | `0x8213FCAC2369AA2B` |  |
| N_ENTITY_MODEL | `0x6DEF2C9A2589560C` |  |
| N_BLOCK_EVENTS | `0x9268240B607556B2` |  |
| N_LOADING_SCREEN | `0x6F9A64F38E2B40A7` |  |
| N_FADED_IN | `0x0430B50DC8065BD9` |  |
| N_GAME_TIMER | `0x582C0998B0981713` | MISC::GET_GAME_TIMER: stops while the game is paused |
| N_DAMAGED_BY | `0xEEBC537984918413` |  |
| N_REL_BETWEEN | `0xF1508EDE145A52C5` |  |
| N_SCEN_TYPE | `0xAA78625DD2FA8E44` | _GET_SCENARIO_POINT_TYPE_PED_IS_USING |
| N_ANY_CONV | `0x0FE6A1905D353621` | _IS_ANY_CONVERSATION_PLAYING: a scripted (story) conversation |
| N_PED_IN_CONV | `0xEE263907AB4E780E` | _IS_PED_IN_ANY_CONVERSATION |
| N_WAYPOINT_AT | `0x43D5F41AED047FF0` | _SET_NEW_WAYPOINT_AT_COORD (x, y, z, flags) |
| N_DRIVE_TO_COORD | `0x9A6288581D5D55D0` | TASK_VEHICLE_DRIVE_TO_COORD (ped, veh, v3, speed, int, model, style, stop range, straight-line) |
| N_HASH64 | `0xD37EFD1FF61FC00A` | _GET_SCRIPT_HASH_KEY_64 (string -> 64-bit key) |
| N_POP_TYPE | `0x492847A4521D779D` | GET_ENTITY_POPULATION_TYPE |
| N_COLLIDED | `0x38B06F0020E78AE1` | ENTITY::HAS_ENTITY_COLLIDED_WITH_ANYTHING |
| N_COWERING | `0x0A8FE2EB4F79373F` | (2.2.1) PED::_IS_PED_COWERING -> int |
| N_CAN_HEAR | `0x5C4FE9FEF1561534` | (2.2.4) PED::_CAN_PED_HEAR_TARGET_PED(ped, target) -> bool |
| N_LAST_BONE | `0x42615B6328A69F09` | (2.2.1) PED::GET_PED_LAST_DAMAGE_BONE(ped, int*) -> bool |
| N_FACE_MOOD | `0x59791CA11BEAE9E6` | (2.2.1) PED::_SET_PLAYER_FACIAL_MOOD(ped, u32 mood, u32 prio 0..6) |
| N_FACE_MOOD_CLR | `0xCFD4D778F92C407C` | (2.2.1) PED::_CLEAR_PLAYER_FACIAL_MOOD(ped) |
| N_HIT_BY_VEH | `0x219A3BDC96A283D9` | ENTITY::HAS_ENTITY_BEEN_DAMAGED_BY_ANY_VEHICLE |
| N_BURNOUT | `0x03F9F3B7C0AFD657` | VEHICLE::IS_VEHICLE_IN_BURNOUT |
| N_HORN | `0x379EC409C764E2E7` | PED::_IS_PED_PRESSING_HORN |
| N_VEH_FIRE | `0xAC4B03AA1BBE659C` | VEHICLE::IS_VEHICLE_ON_FIRE |
| N_VEH_ROLLED | `0xE8C4A6C5DC9806C9` | VEHICLE::_IS_VEHICLE_ROLLED_OVER |
| N_ENGINE_HP | `0xBC4DDF7E6F240053` | VEHICLE::GET_VEHICLE_ENGINE_HEALTH |
| N_DUCKING | `0xD694CD2B5ED980B4` | PED::IS_PED_DUCKING (openrage native DB; 0x4A3A... is _IS_PED_EFFECT_ACTIVE) |
| N_COMBAT_MOVE | `0x65042FA8B2635EFF` | SET_PED_COMBAT_MOVEMENT (ped, 0 still .. 2 offensive) |
| N_COMBAT_RANGE | `0x4DC1B684C39F98B8` | SET_PED_COMBAT_RANGE (ped, 0 near .. 2 far) |
| N_REMOVE_DEFAREA | `0xEF8BAF568B2B1FD7` | REMOVE_PED_DEFENSIVE_AREA (ped, bool) |
| N_SPHERE_DEFAREA | `0x8C68B7FB62CEAE5C` | SET_PED_SPHERE_DEFENSIVE_AREA (ped, Vec3, radius, bool, bool, bool) |
| N_LOS_ENTITY | `0xD2DC5E5303200848` | ENTITY::HAS_ENTITY_CLEAR_LOS_TO_ENTITY |
| N_SILENCED | `0x272EFAD142263DCA` | (2.1.91) _IS_PED_CURRENT_WEAPON_SILENCED (ped) -> bool |
| N_FACING_PED | `0xF5ABA55C28E9B624` | PED::IS_PED_FACING_PED |
| N_IN_COMBAT_WITH | `0x9959D871B7A60E03` | PED::IS_PED_IN_COMBAT(ped, target) |
| N_IS_MISSION_ENTITY | `0xB24B442EEC7E6F09` |  |
| N_GROUP_MEMBER | `0xCB98EE6E644FE1C7` |  |
| N_PLAY_AMBIENT_SPEECH | `0xD72BDB9D71FB0122` |  |
| N_PHONE_TASK | `0x7D0DA88AD501AD08` | (2.0.18) script commands whose argument layouts VIper's notes (github.com/viper-community/viper) document for this game; |
| N_WRITHE | `0xD91829BF21492ADE` | IS_PED_IN_WRITHE (ped) |
| N_DEATH_STATE | `0x7B4746AD264EF619` | GET_PED_DEATH_STATE (ped) -> 0 alive, 4 downed, 5 dying, 6 dead |
| N_RAIN_LEVEL | `0x3ECFDDB46CE4A0B3` | (2.0.88) GET_RAIN_LEVEL () -> f32: how hard it's actually raining (VISE verified) |
| N_WEATHER_STATE | `0xCBD0EB0DF539864D` | (2.0.88) GET_CURR_WEATHER_STATE (Hash* prev, Hash* next, float* mix) (VISE verified) |
| N_GIVE_WPN_COLL | `0x338DA2FB7665FB50` | (2.0.88) _GIVE_WEAPON_COLLECTION_TO_PED (ped, u32 loadout, u32 reason): VISE 0.5 verified |
| N_DROP_WEAPON | `0x1ACCEB7BC3D619F5` | DROP_PED_WEAPON (ped, bool, bool animated) |
| N_TYRE_BURST | `0x0522993D57192214` | IS_VEHICLE_TYRE_BURST (veh, u32 wheel 0..5, bool on_rim) -> bool |
| N_WHEEL_COUNT | `0x3FFEBA819F9FD60A` | GET_VEHICLE_WHEEL_COUNT (veh) -> i32 |
| N_DOOR_COUNT | `0x187C68171888220C` | GET_VEHICLE_DOOR_COUNT (veh) -> i32 (hood and trunk included) |
| N_DOOR_RATIO | `0x098A5D55219FEBD4` |  |
| N_HAS_WEAPON | `0x770BD74372134FD0` | (2.0.53) HAS_PED_GOT_WEAPON (ped, u32 weapon, int, bool): read only |
| N_REMOVE_WEAPON | `0xFF803F19DF75E777` | (2.0.20) REMOVE_WEAPON_FROM_PED (ped, u32 weapon): queued inventory removal |
| N_SHOOT_AT | `0xF3B516B4BECDC0B1` | SET_PED_SHOOTS_AT_COORD (ped, Vec3, i32 ms, u32 pattern, bool force) |
| N_VEH_TINT | `0xF572D40E6E37C972` | SET_VEHICLE_TINT_RGB (veh, r, g, b) |
| N_INTERIOR_OF | `0xA89B909E4BE89767` |  |
| N_DOOR_FULLY_OPEN | `0xC3856EF8851E6EEB` | (2.1.50) IS_VEHICLE_DOOR_FULLY_OPEN (vehicle, door) |
| N_SET_HEALTH | `0x742054EA53D89812` | ENTITY::SET_ENTITY_HEALTH (entity, i32, instigator, b, b): VISE verified |
| N_FOLLOW_OFFSET | `0x1FBF2ED19E1C9F48` |  |
| N_TASK_STATUS | `0x79CD772A880E4147` |  |
| N_NAV_TO_ENTITY | `0x42DF04CF8F2D2B40` | (ped, target, f32 moveBlendRatio, i32) |
| N_NAV_TO_COORD | `0xE2890029CD45BC3A` | (ped, Vec3, f32 moveBlendRatio) |
| N_TASK_CROUCH | `0x679453DC5EB4A040` | (ped, i32 ms) |
| N_TASK_CLIMB | `0xBCAEED0E7626033D` | (ped, bool) |
| N_IS_CLIMBING | `0xB74019DCAC1734B0` | (ped) -> bool |
| N_GOING_COVER | `0xC81A652A609A243A` | (ped) -> int |
| N_AIM_COVER | `0x95CCFF1AC6674ED8` | (ped) -> int |
| N_DRIVE_BY | `0xD88C5E8ED0750F17` | TASK_DRIVE_BY (ped, targetPed, targetVeh, Vec3, f32 dist, i32 accuracy, BOOL underDriving, Hash firing): 12 cells |
| N_VEH_CLASS_E | `0xB9A1D69F41F0839E` | GET_VEHICLE_CLASS (also N_VEH_CLASS, defined further down) |
| N_CLEAR_LAST_DMG | `0xB23102F044E65382` | CLEAR_ENTITY_LAST_DAMAGE_ENTITY (entity) |
| N_REL_GROUPS | `0xC8A5C85240DA1476` | SET_RELATIONSHIP_BETWEEN_GROUPS (rel, group, group) |
| N_PETROL_CAP_LVL | `0x9D3825FF88C2ACF0` |  |
| N_ENGINE_HEALTH | `0xBC4DDF7E6F240053` |  |
| N_BODY_HEALTH | `0x81CC3E91BDEEC47A` |  |
| N_MOD_IN_SLOT | `0x5F92584040AFFA8B` |  |
| N_GOTO_AIM_ENT | `0x152651B84D5E9BBB` | TASK_GO_TO_COORD_WHILE_AIMING_AT_ENTITY |
| N_SHOOT_RATE | `0x66F8AD239EB25FDD` | SET_PED_SHOOT_RATE (ped, int) |
| N_DELETE_DEFERRED_V | `0x18DF83E9A16B15F6` |  |
| N_DELETE_DEFERRED | `0x18DF83E9A16B15F6` |  |
| N_SET_WEAPON_GUID | `0xC2A86DC7ED046A01` | SET_CURRENT_PED_WEAPON_BY_GUID |
| N_ITEM_IN_SLOT | `0x5F92584040AFFA8B` | (vehicle, u32 slot) -> u32 item (0 = empty) |
| N_FIT_ITEM | `0xF8D9720AB9633C40` | (vehicle, u32 item): fits a missing item in its slot |
| N_ADD_ITEM | `0xBAF45734DD937C4E` | ADD_VEHICLE_CUSTOM_ITEM (vehicle, u32): needs an appearance component |
| N_FACTORY_PRESET | `0x6641A3E95C5A9BCF` | APPLY_FACTORY_PRESET (vehicle, u32 preset) |
| N_HAS_PHYSICS | `0x4D5F4AE35AED4C0E` | DOES_ENTITY_HAVE_PHYSICS (entity) -> bool |
| N_IS_JACKING | `0xE2049E25B51B006E` | N_BEING_JACKED is above |

Plus 13 hashes called inline through `nativeOk(0x…)`, and 135 named wrappers (`PED::`, `TASK::`, `ENTITY::`…) from the VISE headers.
