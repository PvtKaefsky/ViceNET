#include "fork_plugin_host.h"

const uint64_t kChecked[] = {
#include "checked_natives.inc"
};
void nativeTable() {
    uint64_t last = 0;
    for (uint64_t id : kChecked) { nativeOk(id); if (!essentialNative(id)) last = id; }
    printf("PLUG-12: %zu ids\n", sizeof kChecked / sizeof kChecked[0]);
    CHECK("PLUG-12", nativeOk(last));
    char cmd[64]; Out& o = g_out; o.reset(); o.raw("NATOFF\t"); o.hex(last, 16); o.ch(0); scpy(cmd, o.buf, sizeof cmd);
    line(cmd);
    CHECK("PLUG-12", !nativeOk(last));
}

extern "C" int main() {
    hostStart(nullptr);
    nativeTable();
    return g_failures != 0;
}
