// (2.5.10) Native Speech Recognition: the two game functions hooked (after native_speech.h).
//
// Build 1.0.2.1 (1794606036) only. Each is placed through VISE's register_hook WITH its first 24 bytes (issue
// #183): VISE refuses the hook when the game's code there is anything else (another build, another mod's patch),
// and then none of this runs. Every read is guarded (native_speech.h); 16 faults and that hook stops capturing for
// the session, the other one carries on. The hooks copy numbers and at most 600 bytes of text into the ring and
// return: no allocation, no lock, no game function, no pipe.
//   0x008DD670(speech)             runs for every active speech, again and again while it plays
//   0x014194C0(manager, record, id) every subtitle, cutscenes included
// The voice-line function 0x02A91C10 (vbankHook) is left as it is: issue #183 says its third argument is filled
// with the words, but nobody has run that, so ViceNet doesn't read it (voiceTextHook stays false).
#pragma once
#include "native_speech.h"


extern "C" void* g_nsrSpeechOrig;
extern "C" void* g_nsrSubOrig;
void* g_nsrSpeechOrig;
void* g_nsrSubOrig;

// the speech object, while the game is in the middle of using it. A line is sent when it starts and again when its
// words first appear (the seen table), never every frame; when the object leaves the playing state its end goes.
extern "C" void nsrOnSpeech(uint64_t sp) {
    if (!g_nsrSpeechOn || !sp) return;
    NsrReadCtx c{0};
    uint32_t state = 0;
    if (!nsrReadU32(c, sp + g_nsrLayout.speechStateOffset, &state)) { nsrRecordReadFailure(false, c.faults); return; }
    uint64_t now = GetTickCount64();
    if (state != g_nsrLayout.playingState) {
        uint32_t inst = 0;
        if (g_nsrSeen.end(sp, &inst)) {
            nsr::Record e;
            memset(&e, 0, sizeof e);
            e.objectToken = sp; e.timestampMs = now; e.instance = inst; e.phase = nsr::PhaseEnd; e.source = nsr::SrcSpeechObject;
            nsrQueueRecord(e);
        }
        return;
    }
    uint64_t line = sp + g_nsrLayout.speechLineOffset, pieces = 0;
    uint32_t voice = 0, key = 0;
    uint16_t n = 0;
    nsrReadU32(c, line + g_nsrLayout.lineVoiceHashOffset, &voice);
    nsrReadU32(c, line + g_nsrLayout.lineTextKeyOffset, &key);
    nsrReadPointer(c, line + g_nsrLayout.linePiecesOffset, &pieces);
    nsrReadU16(c, line + g_nsrLayout.linePieceCountOffset, &n);
    if (c.faults) { nsrRecordReadFailure(false, c.faults); return; }
    // (2.5.12) words really there (not just the pieces set up: the game fills them in a moment later, and 2.5.10/11
    // took the set-up for words, so the update with the real words never came)
    bool words = pieces && n && nsrPiecesHaveText(c, pieces, n);
    uint32_t inst = 0;
    int st = g_nsrSeen.observe(sp, voice, key, words, now, &inst);
    if (st <= 0) return;  // known, nothing new (or the table is full)
    nsr::Record r;
    memset(&r, 0, sizeof r);
    r.timestampMs = now;
    r.instance = inst;
    r.phase = st == 1 ? nsr::PhaseStart : nsr::PhaseUpdate;
    r.voiceHash = voice;
    r.textKey = key;
    if (nsrCaptureSpeechObject(c, sp, &r)) nsrQueueRecord(r);
    nsrRecordReadFailure(false, c.faults);
}

// the subtitle record; rsp: the stack pointer at the function's entry (the return address is at [rsp])
extern "C" void nsrOnSubtitle(uint64_t rec, uint64_t rsp) {
    if (!g_nsrSubOn || !rec) return;
    NsrReadCtx c{0};
    nsr::Record r;
    memset(&r, 0, sizeof r);
    r.timestampMs = GetTickCount64();
    r.phase = nsr::PhaseStart;
    int got = nsrCaptureSubtitle(c, rec, rsp, g_nsrBase, g_nsrEnd, &r);
    if (got) { __atomic_fetch_add(&g_nsrSubs, 1ull, __ATOMIC_RELAXED); nsrQueueRecord(r); }
    else if (r.category == nsr::CatViceNet) __atomic_fetch_add(&g_nsrSkippedMod, 1ull, __ATOMIC_RELAXED);
    nsrRecordReadFailure(true, c.faults);
}

// the detours: the four argument registers and xmm0-3 kept, the capture called, all restored, then on to the game's
// own function (as vnSpkDetour). At the call the stack is 16-aligned with 0x20 of shadow space. The subtitle one
// passes the record (rdx) and its entry stack pointer: 0x68 + four pushes (0x20) = rsp+0x88.
__asm__(
    ".text\n"
    ".globl nsrSpeechDetour\n"
    "nsrSpeechDetour:\n"
    ".intel_syntax noprefix\n"
    "  push rcx\n  push rdx\n  push r8\n  push r9\n"
    "  sub rsp, 0x68\n"
    "  movdqu [rsp+0x20], xmm0\n  movdqu [rsp+0x30], xmm1\n  movdqu [rsp+0x40], xmm2\n  movdqu [rsp+0x50], xmm3\n"
    "  call nsrOnSpeech\n"
    "  movdqu xmm0, [rsp+0x20]\n  movdqu xmm1, [rsp+0x30]\n  movdqu xmm2, [rsp+0x40]\n  movdqu xmm3, [rsp+0x50]\n"
    "  add rsp, 0x68\n"
    "  pop r9\n  pop r8\n  pop rdx\n  pop rcx\n"
    "  jmp qword ptr [rip+g_nsrSpeechOrig]\n"
    ".globl nsrSubtitleDetour\n"
    "nsrSubtitleDetour:\n"
    "  push rcx\n  push rdx\n  push r8\n  push r9\n"
    "  sub rsp, 0x68\n"
    "  movdqu [rsp+0x20], xmm0\n  movdqu [rsp+0x30], xmm1\n  movdqu [rsp+0x40], xmm2\n  movdqu [rsp+0x50], xmm3\n"
    "  mov rcx, rdx\n"
    "  lea rdx, [rsp+0x88]\n"
    "  call nsrOnSubtitle\n"
    "  movdqu xmm0, [rsp+0x20]\n  movdqu xmm1, [rsp+0x30]\n  movdqu xmm2, [rsp+0x40]\n  movdqu xmm3, [rsp+0x50]\n"
    "  add rsp, 0x68\n"
    "  pop r9\n  pop r8\n  pop rdx\n  pop rcx\n"
    "  jmp qword ptr [rip+g_nsrSubOrig]\n"
    ".att_syntax prefix\n");
extern "C" void nsrSpeechDetour();
extern "C" void nsrSubtitleDetour();

vise_handle_t g_nsrSpeechHook, g_nsrSubHook;

// the game module's range, for the subtitle's caller check
bool nsrResolveLayout() {
    uint8_t* b = vhsGameBase();
    if (!b || !readable(uint64_t(b), 0x400)) { g_nsrWhy = "the game module wasn't found"; return false; }
    uint32_t lfa = *reinterpret_cast<uint32_t*>(b + 0x3C);
    if (lfa > 0x300 || !readable(uint64_t(b + lfa), 0x58)) { g_nsrWhy = "the game module's header isn't readable"; return false; }
    g_nsrBase = uint64_t(b);
    g_nsrEnd = g_nsrBase + *reinterpret_cast<uint32_t*>(b + lfa + 0x50);  // SizeOfImage
    if (g_nsrEnd <= g_nsrBase + g_nsrLayout.subtitleRVA) { g_nsrWhy = "the game module is smaller than expected"; return false; }
    return true;
}
// the build, VISE's hook API and the module; the functions' own bytes are VISE's check (expected bytes)
bool nsrValidateLayout() {
    if (getGameVersion() != kVhsBuild) { g_nsrWhy = "not game build 1.0.2.1"; return false; }
    if (!g_host || g_host->abi_minor < 6 || g_host->size < sizeof(vn_host_api_v16)) { g_nsrWhy = "VISE is older than ABI 1.6 (no game function hooks)"; return false; }
    int32_t present = 0;
    static const char cap[] = "hooks";
    if (g_host->query_capability(g_host->ctx, vise_str_view_t{cap, sizeof(cap) - 1}, &present) != VISE_OK || !present) { g_nsrWhy = "VISE reports no hooks capability"; return false; }
    return nsrResolveLayout();
}
const char* nsrHookWhy(vise_status_t st) {
    return st == VISE_ERR_NOT_FOUND ? "doesn't start with the expected bytes (another game build?)"
         : st == VISE_ERR_NOT_SUPPORTED ? "can't be hooked (VISE refused it)"
         : st == VISE_ERR_ALREADY_REGISTERED ? "is already hooked by another plugin"
         : "couldn't be hooked by VISE";
}
char g_nsrWhyBuf[160];
void nsrSetWhy(const char* what, vise_status_t st) {
    scpy(g_nsrWhyBuf, what, sizeof g_nsrWhyBuf);
    appendS(g_nsrWhyBuf, sizeof g_nsrWhyBuf, nsrHookWhy(st));
    g_nsrWhy = g_nsrWhyBuf;
}
bool nsrInstallSpeechHook() {
    if (g_nsrSpeechHooked) return true;
    const vn_host_api_v16* h = (const vn_host_api_v16*)g_host;
    vn_hook_desc_v1 d{sizeof(vn_hook_desc_v1), 0, g_nsrLayout.speechUpdateRVA, (void*)&nsrSpeechDetour, &g_nsrSpeechOrig, nsr::kSpeechPro, 24, 0};
    vise_status_t st = h->register_hook(g_host->ctx, &d, &g_nsrSpeechHook);
    if (st == VISE_OK && g_nsrSpeechOrig) g_nsrSpeechHooked = true;
    else nsrSetWhy("the speech function ", st);
    char m[96]; scpy(m, "ViceNet: NSR speech hook ", sizeof m); appendS(m, sizeof m, g_nsrSpeechHooked ? "placed" : "not placed"); logLine(m);
    return g_nsrSpeechHooked;
}
bool nsrInstallSubtitleHook() {
    if (g_nsrSubHooked) return true;
    const vn_host_api_v16* h = (const vn_host_api_v16*)g_host;
    vn_hook_desc_v1 d{sizeof(vn_hook_desc_v1), 0, g_nsrLayout.subtitleRVA, (void*)&nsrSubtitleDetour, &g_nsrSubOrig, nsr::kSubtitlePro, 24, 0};
    vise_status_t st = h->register_hook(g_host->ctx, &d, &g_nsrSubHook);
    if (st == VISE_OK && g_nsrSubOrig) g_nsrSubHooked = true;
    else nsrSetWhy("the subtitle function ", st);
    char m[96]; scpy(m, "ViceNet: NSR subtitle hook ", sizeof m); appendS(m, sizeof m, g_nsrSubHooked ? "placed" : "not placed"); logLine(m);
    return g_nsrSubHooked;
}
// Off only stops the capture: a placed detour stays and passes straight on (as vbankHook's does), since taking a
// hook away while a game thread may be inside it isn't safe.
void nsrRemoveSpeechHook() { g_nsrSpeechOn = false; }
void nsrRemoveSubtitleHook() { g_nsrSubOn = false; }

// NSRCFG <speech 0|1> <subtitles 0|1> <cutscenes 0|1> <diagnostics 0|1>: from ViceNet.exe's settings (native or
// hybrid: 1 1; legacy Whisper or off: 0 0). Hooks are placed the first time they're wanted; answers nspeechstatus.
void nsrConfigure(bool speech, bool subs, bool cutscene, bool diag) {
    g_nsrWantCutscene = cutscene;
    g_nsrDiag = diag;
    bool want = speech || subs;
    if (want && !g_nsrWanted) {  // switched on: a clean start
        g_nsrSeen.reset();
        g_nsrSpeechFaults = g_nsrSubFaults = 0;
        g_nsrSpeechTrip = g_nsrSubTrip = false;
    }
    g_nsrWanted = want;
    nsrResetSession();  // a (re)connect or a settings change: no occurrence of before carries over
    if (!want) { nsrRemoveSpeechHook(); nsrRemoveSubtitleHook(); g_nsrWhy = "switched off in ViceNet's settings"; nsrSendStatus(); return; }
    g_nsrWhy = "";
    if (!nsrValidateLayout()) { g_nsrSpeechOn = g_nsrSubOn = false; nsrSendStatus(); return; }
    if (speech && nsrInstallSpeechHook()) g_nsrSpeechOn = !g_nsrSpeechTrip; else nsrRemoveSpeechHook();
    if (subs && nsrInstallSubtitleHook()) g_nsrSubOn = !g_nsrSubTrip; else nsrRemoveSubtitleHook();
    nsrSendStatus();
}
