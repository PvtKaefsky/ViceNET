// The driver dies at the wheel with you in the car: a companion pulls the body out and takes over, at once, also while the car is still
// rolling. The game has its own clips for it (gameplay@vehicles@car@jack@<class>@default@front_right@normal@shuffle_dead@to_front_left: intro, loop,
// outro, about 9 s), from the front passenger seat. Somebody in the back moves to that seat first (there are no clips from back to front). You in it, or
// they're outside: the usual pull through the driver's door (front_left@normal@dead), once the car stands. This only decides the next order; vicenet.cpp
// gives it (passengerkey.h).
enum : int { DW_NONE = 0, DW_SLIDE, DW_ENTER, DW_FRONT, DW_OUT, DW_WALK, DW_PULL, DW_FORCE, DW_GIVEUP };
struct DeadWheel { int last = DW_NONE; unsigned long long at = 0, since = 0; };

// seat: where the one who takes over sits in this car (0 front, more: the back), -2 outside. frontFree: nobody in the front passenger seat. door: they
// stand at the driver's door. pulling: the game says they are at it. An order is given once; DW_NONE: wait.
inline int deadWheelStep(DeadWheel& d, int seat, bool frontFree, bool door, bool pulling, float speed, unsigned long long now) {
    if (!d.since) d.since = now;
    auto order = [&](int what) { d.last = what; d.at = now; return what; };
    const unsigned long long t = d.last ? now - d.at : 0;
    if (d.last == DW_FORCE) return t > 3000 ? order(DW_GIVEUP) : DW_NONE;
    if (d.last == DW_GIVEUP) return DW_NONE;
    if (pulling && t < 20000) return DW_NONE;
    if (seat == 0) {
        if (d.last != DW_SLIDE && d.last != DW_ENTER) return order(DW_SLIDE);
        if (t < 3000) return DW_NONE;                       // nothing after 3 s: the other way round
        return d.last == DW_SLIDE ? order(DW_ENTER) : t > 5000 ? order(DW_FORCE) : DW_NONE;
    }
    if (seat > 0 && frontFree && (d.last != DW_FRONT || t > 1000)) return order(DW_FRONT);
    if (seat > 0 && frontFree) return DW_NONE;
    if (d.last != DW_PULL && speed > 2.5f) return now - d.since > 60000 ? order(DW_GIVEUP) : DW_NONE;  // nobody gets out of, or into, a moving car
    if (now - d.since > 90000) return order(DW_FORCE);
    if (seat > 0) return d.last != DW_OUT || t > 6000 ? order(DW_OUT) : DW_NONE;
    if (d.last == DW_PULL) return t > 12000 ? order(DW_FORCE) : DW_NONE;
    if (door) return order(DW_PULL);
    return d.last != DW_WALK || t > 1500 ? order(DW_WALK) : DW_NONE;
}
