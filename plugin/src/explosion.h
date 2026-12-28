#pragma once
// A broken hydrant is no explosion. To the game the water that shoots out of one is an "explosion" too, and so are
// steam, an extinguisher, smoke, a flare: asked for any type (-1), it said yes, and the news and everyone near spoke of an explosion.
// The jet also hid a real one next to it, because only the moment the answer turns to yes counts.
// The numbers are this build's own (1.0.2.1; GTA V's are others). A number without a known name still counts as an explosion.
constexpr int BLAST_LAST = 67;
constexpr int NO_BLAST[] = {
    8, 9, 10, 63, 52,        // jets: steam, flame, water from a hydrant, the same at low pressure, air
    13, 14,                  // smoke grenade, tear gas
    16, 46, 47, 48,          // extinguishers
    20, 37};                 // bird droppings, a flare
constexpr bool blastTag(int tag) {
    if (tag < 0 || tag > BLAST_LAST) return false;
    for (int t : NO_BLAST) if (t == tag) return false;
    return true;
}
