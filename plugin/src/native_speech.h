// (2.5.10) Native Speech Recognition (NSR, issue #183): what the game itself holds about each spoken line.
// Included in vicenet.cpp after entPtr, the ped list, the mute rules and the pipe (Out / sendLine).
//
// What it reads (build 1.0.2.1 only, every read guarded; the layout below is issue #183's):
//   the speech object: who speaks (the ped behind the voice, else the fallback id), to whom, the speech type, the
//   line's words (pieces of game strings), its voice hash, text key and display mode;
//   the subtitle record: the words, the speaker's name key, speaker and listener, kind, duration, and which game
//   code made it (live speech, cutscene, timed scene / TV-radio, or a mod).
// What it never does: call a game function from a hook, keep a game pointer for later, allocate in a hook, make up
// text (a line without words is sent without words), or make a person out of an id it can't match to a ped.
//
// The hooks (native_speech_hooks.h) copy into g_nsrRing; nsrTick (the script tick) drains at most 48 records a
// frame, matches the game's raw ids to peds (SCRIPT_HANDLE_TO_ENTITY, byte-verified, then +0x9C), reads names
// and missing words through VISE::_GET_TEXT_LABEL, and sends
//   {"t":"nspeech","ph":"start|update|end","i":N,...}   one occurrence: start, then updates, then one end
//   {"t":"nspeechstatus",...}                            hooks, counters, why not
#pragma once
#include "native_speech_buffer.h"

struct NativeSpeechLayout {
    uint64_t speechUpdateRVA, subtitleRVA, subtitleAddRet;
    uint32_t speechStateOffset, speechVoiceOffset, speechSpeakerOffset, speechListenerOffset, speechTypeOffset, speechLineOffset;
    uint32_t linePiecesOffset, linePieceCountOffset, pieceStride, lineVoiceHashOffset, lineTextKeyOffset, lineDisplayModeOffset;
    uint32_t voicePedOffset, pedTypeOffset, pedIdOffset;
    uint32_t subTextOffset, subNameKeyOffset, subSpeakerOffset, subListenerOffset, subKindOffset, subDurationOffset;
    uint32_t invalidListener, playingState, pedType;
};
const NativeSpeechLayout g_nsrLayout = {
    0x008DD670ull, 0x014194C0ull, 0x01419496ull,
    0x214, 0x1A8, 0x1A4, 0x19C, 0x1F4, 0xB0,
    0x00, 0x08, 0x20, 0x20, 0x2C, 0x48,
    0x40, 0x30, 0x9C,
    0x10, 0x20, 0x2C, 0x30, 0x40, 0x48,
    0x1FFFF, 5, 3,
};
constexpr int kNsrMaxPieces = 32;
// the first 24 bytes of each hooked function (issue #183): VISE places a hook only where the game has exactly these
namespace nsr {
const uint8_t kSpeechPro[24] = {0x56, 0x48, 0x83, 0xEC, 0x20, 0x83, 0xB9, 0x14, 0x02, 0x00, 0x00, 0x05,
                                0x74, 0x06, 0x48, 0x83, 0xC4, 0x20, 0x5E, 0xC3, 0x48, 0x89, 0xCE, 0xE8};
const uint8_t kSubtitlePro[24] = {0x56, 0x57, 0x53, 0x48, 0x83, 0xEC, 0x20, 0x48, 0x89, 0xCB, 0x48, 0x89,
                                  0xD1, 0x44, 0x89, 0xC7, 0x48, 0x89, 0xD6, 0xE8, 0x88, 0x00, 0x00, 0x00};
}  // namespace nsr


// ---------------------------------------------------------------- guarded reads
// Only a user-mode range check up front; the read itself sits in __try, since the object can be freed or reused
// between any check and the read. A fault counts on the caller's context (each hook has its own breaker).
struct NsrReadCtx { uint32_t faults; };
inline bool nsrIsReadableAddress(uint64_t a, size_t n) { return a >= 0x10000ull && a + n < 0x800000000000ull && a + n > a; }
}  // namespace (the raw copy is a plain C function outside it)
// The copy itself is a separate function that is never inlined: clang's __try (x64, no -fasync-exceptions) only
// guards calls, so a read written inline in the __try body would have no handler at all and a fault would take
// the game down. A fault inside this call is caught by nsrCopyBytes' __except.
extern "C" __attribute__((noinline)) void nsrRawCopy(void* dst, const void* src, size_t n) {
    volatile uint8_t* d = static_cast<volatile uint8_t*>(dst);
    const volatile uint8_t* s = static_cast<const volatile uint8_t*>(src);
    for (size_t i = 0; i < n; ++i) d[i] = s[i];
}
namespace {
bool nsrCopyBytes(NsrReadCtx& c, void* dst, uint64_t src, size_t n) {
    if (!nsrIsReadableAddress(src, n)) return false;
    __try {
        nsrRawCopy(dst, reinterpret_cast<const void*>(src), n);
        return true;
    } __except (1) {
        ++c.faults;
        return false;
    }
}
inline bool nsrReadU8(NsrReadCtx& c, uint64_t a, uint8_t* r) { return r && nsrCopyBytes(c, r, a, 1); }
inline bool nsrReadU16(NsrReadCtx& c, uint64_t a, uint16_t* r) { return r && nsrCopyBytes(c, r, a, 2); }
inline bool nsrReadU32(NsrReadCtx& c, uint64_t a, uint32_t* r) { return r && nsrCopyBytes(c, r, a, 4); }
inline bool nsrReadPointer(NsrReadCtx& c, uint64_t a, uint64_t* r) {
    if (!r || !nsrCopyBytes(c, r, a, 8)) return false;
    if (*r && !nsrIsReadableAddress(*r, 1)) *r = 0;
    return true;
}
inline bool nsrIsValidRawEntityId(uint32_t id) { return nsr::validRawId(id) && id != g_nsrLayout.invalidListener; }
// a game string at `a` appended to out (the 16 bytes copied first, then the heap text, each guarded)
bool nsrCopyGameString(NsrReadCtx& c, uint64_t a, char* out, int cap) {
    uint8_t hdr[16];
    if (!nsrCopyBytes(c, hdr, a, 16)) return false;
    nsr::GameStr g = nsr::decodeGameString(hdr);
    if (g.inl) return nsr::appendPiece(out, cap, reinterpret_cast<const char*>(hdr), g.len) > 0;
    if (!g.ptr || g.len <= 0) return false;
    char tmp[nsr::kTextMax];
    int n = g.len < int(sizeof tmp) ? g.len : int(sizeof tmp);
    if (!nsrCopyBytes(c, tmp, g.ptr, size_t(n))) return false;
    return nsr::appendPiece(out, cap, tmp, n) > 0;
}

// ---------------------------------------------------------------- capture (called from the hooks only)
struct NativeSpeechPiece { uint32_t index; char text[nsr::kTextMax]; };
bool nsrReadSpeechPiece(NsrReadCtx& c, uint64_t pieces, uint32_t i, char* out, int cap) {
    return nsrCopyGameString(c, pieces + uint64_t(i) * g_nsrLayout.pieceStride, out, cap);
}
// (2.5.12) any of the first pieces holds text yet (16 bytes of each read, guarded; the heap text's first byte)
bool nsrPiecesHaveText(NsrReadCtx& c, uint64_t pieces, uint16_t n) {
    for (uint32_t i = 0; i < n && i < 4; ++i) {
        uint8_t hdr[16];
        if (!nsrCopyBytes(c, hdr, pieces + uint64_t(i) * g_nsrLayout.pieceStride, 16)) return false;
        nsr::GameStr g = nsr::decodeGameString(hdr);
        if (g.inl) { if (g.len > 0) return true; continue; }
        if (!g.ptr || g.len <= 0) continue;
        uint8_t first = 0;
        if (nsrCopyBytes(c, &first, g.ptr, 1) && first) return true;
    }
    return false;
}
// every piece in order, into one text (pieces may be empty; at most 32)
bool nsrReadSpeechPieces(NsrReadCtx& c, uint64_t line, nsr::Record* r) {
    uint64_t pieces = 0;
    uint16_t n = 0;
    if (!nsrReadPointer(c, line + g_nsrLayout.linePiecesOffset, &pieces) || !nsrReadU16(c, line + g_nsrLayout.linePieceCountOffset, &n)) return false;
    r->pieceCount = n;
    if (!pieces || !n) return false;
    for (uint32_t i = 0; i < n && i < uint32_t(kNsrMaxPieces); ++i) nsrReadSpeechPiece(c, pieces, i, r->text, nsr::kTextMax);
    nsr::cleanText(r->text);
    return r->text[0] != 0;
}
bool nsrExtractSpeaker(NsrReadCtx& c, uint64_t sp, nsr::Record* r) {
    uint64_t voice = 0, ped = 0;
    uint8_t type = 0;
    uint32_t id = 0;
    if (nsrReadPointer(c, sp + g_nsrLayout.speechVoiceOffset, &voice) && voice &&
        nsrReadPointer(c, voice + g_nsrLayout.voicePedOffset, &ped) && ped &&
        nsrReadU8(c, ped + g_nsrLayout.pedTypeOffset, &type) && type == g_nsrLayout.pedType &&
        nsrReadU32(c, ped + g_nsrLayout.pedIdOffset, &id) && nsrIsValidRawEntityId(id)) {
        r->rawSpeakerId = id;
        r->flags |= 1;
        return true;
    }
    if (nsrReadU32(c, sp + g_nsrLayout.speechSpeakerOffset, &id) && nsrIsValidRawEntityId(id)) {
        r->rawSpeakerId = id;
        r->flags |= 1 | 8;  // bit3: the fallback id (not checked to be a ped)
        return true;
    }
    return false;
}
bool nsrExtractListener(NsrReadCtx& c, uint64_t sp, nsr::Record* r) {
    uint32_t id = 0;
    if (!nsrReadU32(c, sp + g_nsrLayout.speechListenerOffset, &id)) return false;
    if (id == g_nsrLayout.invalidListener || !nsrIsValidRawEntityId(id)) return false;
    r->rawListenerId = id;
    r->flags |= 2;
    return true;
}
bool nsrExtractSpeechType(NsrReadCtx& c, uint64_t sp, nsr::Record* r) { return nsrReadU32(c, sp + g_nsrLayout.speechTypeOffset, &r->speechType); }
bool nsrExtractSpeechLine(NsrReadCtx& c, uint64_t sp, nsr::Record* r) {
    uint64_t line = sp + g_nsrLayout.speechLineOffset;
    nsrReadU32(c, line + g_nsrLayout.lineDisplayModeOffset, &r->displayMode);
    if (nsrReadSpeechPieces(c, line, r)) r->flags |= 4;
    return true;
}
// 0: not playing (or unreadable), 1: captured (words or not: a line without words is still a line)
int nsrCaptureSpeechObject(NsrReadCtx& c, uint64_t sp, nsr::Record* r) {
    uint32_t state = 0;
    if (!nsrReadU32(c, sp + g_nsrLayout.speechStateOffset, &state) || state != g_nsrLayout.playingState) return 0;
    r->objectToken = sp;
    r->source = nsr::SrcSpeechObject;
    nsrExtractSpeaker(c, sp, r);
    nsrExtractListener(c, sp, r);
    nsrExtractSpeechType(c, sp, r);
    nsrExtractSpeechLine(c, sp, r);
    return 1;
}
// the subtitle's source. Through SUBTITLE_ADD the return address is inside it, and the one who called it is 0x40
// bytes further up (issue #183). ViceNet doesn't lean on that alone: its own subtitles (outside the game's code)
// are also recognised on the Go side by the occurrence markers (native_speech_reactions.go).
nsr::Category nsrClassifySubtitleCaller(NsrReadCtx& c, uint64_t rsp, bool hasPedOrName, uint64_t* rvaOut, uint64_t base, uint64_t end) {
    uint64_t ret = 0;
    *rvaOut = 0;
    if (!nsrReadPointer(c, rsp, &ret)) return nsr::CatUnknown;
    bool in = ret >= base && ret < end;
    uint64_t rva = in ? ret - base : 0;
    if (in && rva == g_nsrLayout.subtitleAddRet) {
        uint64_t up = 0;
        if (!nsrReadPointer(c, rsp + 0x40, &up)) return nsr::CatUnknown;
        in = up >= base && up < end;
        rva = in ? up - base : 0;
    }
    *rvaOut = rva;
    return nsr::classifyCaller(rva, in, hasPedOrName);
}
inline bool nsrIsMediaSubtitle(nsr::Category k) { return k == nsr::CatMedia; }
inline bool nsrIsCutsceneSubtitle(nsr::Category k) { return k == nsr::CatCutscene; }
inline bool nsrIsViceNETSubtitle(nsr::Category k) { return k == nsr::CatViceNet; }
// 0: nothing (dropped by the game, no words, or a mod's own), 1: captured
int nsrCaptureSubtitle(NsrReadCtx& c, uint64_t rec, uint64_t rsp, uint64_t base, uint64_t end, nsr::Record* r) {
    uint32_t kind = 0;
    if (!nsrReadU32(c, rec + g_nsrLayout.subKindOffset, &kind) || kind == 0) return 0;
    r->objectToken = rec;
    r->source = nsr::SrcSubtitle;
    nsrReadU32(c, rec + g_nsrLayout.subNameKeyOffset, &r->nameKey);
    nsrReadU32(c, rec + g_nsrLayout.subSpeakerOffset, &r->rawSpeakerId);
    nsrReadU32(c, rec + g_nsrLayout.subListenerOffset, &r->rawListenerId);
    nsrReadU32(c, rec + g_nsrLayout.subDurationOffset, &r->durationRaw);
    if (nsrIsValidRawEntityId(r->rawSpeakerId)) r->flags |= 1; else r->rawSpeakerId = 0;
    if (nsrIsValidRawEntityId(r->rawListenerId)) r->flags |= 2; else r->rawListenerId = 0;
    // (2.5.13) only a speaker id makes a timed scene someone's line: TV shows, songs and ads come with speaker names
    r->category = nsrClassifySubtitleCaller(c, rsp, (r->flags & 1) != 0, &r->caller, base, end);
    if (nsrIsViceNETSubtitle(nsr::Category(r->category))) return 0;
    nsrCopyGameString(c, rec + g_nsrLayout.subTextOffset, r->text, nsr::kTextMax);
    nsr::cleanText(r->text);
    if (!r->text[0]) return 0;
    r->flags |= 4;
    return 1;
}

// ---------------------------------------------------------------- the capture state (hooks write, tick reads)
nsr::Ring<2048> g_nsrRing;
nsr::SeenTable<128> g_nsrSeen;
volatile bool g_nsrSpeechOn, g_nsrSubOn;        // capturing: hook placed, wanted, breaker not tripped
volatile uint32_t g_nsrSpeechFaults, g_nsrSubFaults;
volatile uint64_t g_nsrStarts, g_nsrUpdates, g_nsrEnds, g_nsrWithText, g_nsrSubs, g_nsrSkippedMod, g_nsrDupSuppressed;
uint64_t g_nsrBase, g_nsrEnd;                   // the game module (set before the hooks are placed)
bool g_nsrSpeechTrip, g_nsrSubTrip;              // a breaker tripped (told once)

void nsrQueueRecord(const nsr::Record& r) { g_nsrRing.push(r); }
void nsrResetBuffer() {
    nsr::Record r;
    while (g_nsrRing.pop(&r)) {}
}
void nsrRecordReadFailure(bool subtitle, uint32_t n) {
    if (!n) return;
    volatile uint32_t& f = subtitle ? g_nsrSubFaults : g_nsrSpeechFaults;
    if (__atomic_add_fetch(&f, n, __ATOMIC_RELAXED) >= 16) {  // that hook only: the other one carries on
        if (subtitle) g_nsrSubOn = false; else g_nsrSpeechOn = false;
    }
}
inline uint64_t nsrRecordDroppedEvent() { return g_nsrRing.dropped; }

// ---------------------------------------------------------------- the script tick side
// Raw game id -> script entity, rebuilt from the ped list (the same peds the snapshot sends) at most every 200 ms
// while lines come in. Cleared on every enable and whenever the pipe drops; a ped no longer in the list is gone
// from the index at the next rebuild, so an id the game hands to a new ped never points at the old one.
struct NativeEntityIndexEntry { uint32_t raw; Entity ped; bool player; int slot; };
NativeEntityIndexEntry g_nsrIdx[MAXPEDS + 1];
int g_nsrIdxN;
uint64_t g_nsrIdxAt;
uint64_t g_nsrUnresolved, g_nsrResolved, g_nsrListeners, g_nsrNoListener;

bool nsrGetRawEntityId(const Entity& e, uint32_t* out) {
    uint64_t p = entPtr(e);
    if (!p) return false;
    NsrReadCtx c{0};
    uint32_t id = 0;
    if (!nsrReadU32(c, p + g_nsrLayout.pedIdOffset, &id) || !nsrIsValidRawEntityId(id)) return false;
    *out = id;
    return true;
}
void nsrClearEntityIndex() { g_nsrIdxN = 0; g_nsrIdxAt = 0; }
void nsrRefreshEntityIndex(uint64_t now) {
    if (g_nsrIdxAt && now < g_nsrIdxAt + 200) return;
    g_nsrIdxAt = now;
    g_nsrIdxN = 0;
    Entity me = PLAYER::PLAYER_PED_ID();
    uint32_t id = 0;
    if (me.valid() && nsrGetRawEntityId(me, &id)) g_nsrIdx[g_nsrIdxN++] = NativeEntityIndexEntry{id, me, true, -1};
    for (int i = 0; i < g_pedCount && g_nsrIdxN < MAXPEDS + 1; ++i) {
        if (!g_peds[i].valid() || (me.valid() && g_peds[i] == me)) continue;
        if (nsrGetRawEntityId(g_peds[i], &id)) g_nsrIdx[g_nsrIdxN++] = NativeEntityIndexEntry{id, g_peds[i], false, i};
    }
}
const NativeEntityIndexEntry* nsrResolveScriptEntity(uint32_t raw) {
    if (!nsrIsValidRawEntityId(raw)) return nullptr;
    for (int i = 0; i < g_nsrIdxN; ++i) if (g_nsrIdx[i].raw == raw) return &g_nsrIdx[i];
    return nullptr;
}

// VISE::_GET_TEXT_LABEL ("u32,buf,i32->i32", VISE 0.5.0+): the text for a key in the player's language, 0 bytes
// if there is none. Used for subtitle speaker names, and for a line's words only once keys and memory text have
// been seen to agree (g_nsrKeyOk): issue #183 expects the line's text key to be a label key, but nobody has
// checked, so ViceNet checks it live (5 agreements, no disagreement) before it trusts a key alone.
uint32_t g_nsrKeyAgree, g_nsrKeyDisagree;
bool nsrResolveTextKey(uint32_t key, char* out, int cap) {
    out[0] = 0;
    if (!g_nGetLabel || !key || cap < 2) return false;
    int32_t n = vh::invoke<int32_t>(g_nGetLabel, key, reinterpret_cast<Any>(out), cap > 512 ? 512 : cap);
    if (n <= 0) { out[0] = 0; return false; }
    if (n >= cap) n = cap - 1;
    out[n] = 0;
    for (int i = 0; i < n; ++i) if ((unsigned char)out[i] < 0x20) out[i] = ' ';
    nsr::cleanText(out);
    return out[0] != 0;
}
inline bool nsrKeyTrusted() { return g_nsrKeyAgree >= 5 && g_nsrKeyDisagree == 0; }
bool nsrExtractLocalizedText(uint32_t key, char* out, int cap) { return nsrKeyTrusted() && nsrResolveTextKey(key, out, cap); }
// a line that came with its own words: does its key give the same words? (counts toward trusting keys)
void nsrCheckKey(uint32_t key, const char* memText) {
    if (!g_nGetLabel || !key || !memText[0] || g_nsrKeyDisagree > 0 || g_nsrKeyAgree >= 64) return;
    char lab[512];
    if (!nsrResolveTextKey(key, lab, sizeof lab)) return;  // no text for the key: proves nothing
    if (nsr::textEq(lab, memText)) ++g_nsrKeyAgree; else ++g_nsrKeyDisagree;
}

// one occurrence as the tick knows it
struct NSRTrackedSpeech {
    uint32_t instanceId;      // the hook's instance (speech objects) or the tick's own (subtitle-only lines)
    uint64_t objectToken;     // compared only
    uint64_t startedMs, lastSeenMs, endAtMs;
    uint32_t rawSpeakerId, rawListenerId, voiceHash, textKey;
    Entity speaker, listener;
    bool speakerPlayer, listenerPlayer;
    bool active, textPublished, subtitleOnly, legacyOn, muted, vicenet, fallback, unresolvedCounted;
    uint8_t category;
    uint32_t textHash;
};
NSRTrackedSpeech g_nsrTrack[96];
uint32_t g_nsrOwnInstance = 0x80000000u;  // subtitle-only occurrences: a range the hook never reaches

inline uint32_t nsrHash(const char* s) { uint32_t h = 2166136261u; for (; *s; ++s) h = (h ^ uint8_t(*s)) * 16777619u; return h; }
NSRTrackedSpeech* nsrFindTrackedSpeech(uint32_t instance) {
    for (auto& t : g_nsrTrack) if (t.active && t.instanceId == instance) return &t;
    return nullptr;
}
void nsrResetTrackedSpeech() { for (auto& t : g_nsrTrack) t = NSRTrackedSpeech{}; }

// ViceNet's own lines: the lip-sync lines it plays on the people it voices, and voice samples it asks for
bool nsrIsViceNetSpeaker(const Entity& p) {
    if (!p.valid()) return false;
    if (isSampling(p)) return true;
    if (g_lipsync) for (auto& sp : g_speaking) if (sp.valid() && sp == p) return true;
    return false;
}
// ViceNet stops this ped's vanilla lines (the same rule the mute loop uses)
bool nsrMarkSpeechMuted(const NativeEntityIndexEntry* e) {
    if (!e || e->player || e->slot < 0 || e->slot >= g_pedCount) return false;
    int i = e->slot;
    return g_muteSpeech && nativeOk(N_STOP_AMBIENT_SPEECH) && !isSampling(g_peds[i]) && !g_pedProt[i] && !voiceNeeded(i) && shouldMute(i);
}
// trackSpeech saw the game's ambient speech playing on this ped: a line now playing is heard (unless muted)
void nsrObserveLegacySpeechStart(const Entity& p) {
    for (auto& t : g_nsrTrack) if (t.active && t.speaker.valid() && t.speaker == p) t.legacyOn = true;
}
void nsrObserveLegacySpeechEnd(const Entity&) {}  // the end comes from the speech object itself (or its timeout)

const char* nsrCatName(uint8_t k) {
    switch (k) { case nsr::CatAmbient: return "ambient"; case nsr::CatScripted: return "scripted"; case nsr::CatCutscene: return "cutscene";
                 case nsr::CatMedia: return "media"; case nsr::CatViceNet: return "vicenet"; default: return "unknown"; }
}
bool g_nsrWantCutscene, g_nsrDiag;

void nsrSend(const NSRTrackedSpeech& t, const char* phase, const char* src, const char* text, const char* textSrc,
             const char* name, uint32_t speechType, uint32_t displayMode, uint32_t durRaw, bool interrupted, uint32_t pieces) {
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("nspeech"); o.key("ph"); o.str(phase); o.ki("i", int64_t(t.instanceId));
    o.key("src"); o.str(src); o.key("cat"); o.str(nsrCatName(t.category)); o.ki("ms", int64_t(nowMs()));
    if (t.speaker.valid()) { o.key("spk"); o.id(t.speaker); }
    if (t.listener.valid()) { o.key("lis"); o.id(t.listener); }
    if (t.rawSpeakerId) o.ki("rs", int64_t(t.rawSpeakerId));
    if (t.rawListenerId) o.ki("rl", int64_t(t.rawListenerId));
    o.kb("pl", t.speakerPlayer); o.kb("lpl", t.listenerPlayer);
    if (t.voiceHash) o.ki("vh", int64_t(t.voiceHash));
    if (t.textKey) o.ki("key", int64_t(t.textKey));
    if (speechType) o.ki("st", int64_t(speechType));
    o.ki("dm", int64_t(displayMode));
    if (pieces) o.ki("pc", int64_t(pieces));
    if (text && text[0]) { o.key("txt"); o.str(text); o.key("tsrc"); o.str(textSrc); }
    if (name && name[0]) { o.key("name"); o.str(name); }
    if (durRaw) o.ki("dur", int64_t(durRaw));
    o.kb("mut", t.muted); o.kb("vn", t.vicenet); o.kb("legacy", t.legacyOn);
    if (t.fallback) o.kb("fb", true);
    if (interrupted) o.kb("int", true);
    o.ch('}');
    sendLine();
}

void nsrFillIdentity(NSRTrackedSpeech& t, const nsr::Record& r) {
    if (r.rawSpeakerId && (!t.speaker.valid() || t.rawSpeakerId != r.rawSpeakerId)) {
        t.rawSpeakerId = r.rawSpeakerId;
        t.fallback = (r.flags & 8) != 0;
        const NativeEntityIndexEntry* e = nsrResolveScriptEntity(r.rawSpeakerId);
        if (e) {
            t.speaker = e->ped; t.speakerPlayer = e->player;
            t.vicenet = t.vicenet || nsrIsViceNetSpeaker(e->ped);
            t.muted = t.muted || nsrMarkSpeechMuted(e);
            ++g_nsrResolved;
        } else if (!t.unresolvedCounted) { t.unresolvedCounted = true; ++g_nsrUnresolved; }  // kept as a raw id; never made into a person
    }
    if (r.rawListenerId && (!t.listener.valid() || t.rawListenerId != r.rawListenerId)) {
        t.rawListenerId = r.rawListenerId;
        const NativeEntityIndexEntry* e = nsrResolveScriptEntity(r.rawListenerId);
        if (e) { t.listener = e->ped; t.listenerPlayer = e->player; }
        ++g_nsrListeners;
    }
}
NSRTrackedSpeech* nsrSlot(uint64_t now) {
    NSRTrackedSpeech* best = nullptr;
    for (auto& t : g_nsrTrack) {
        if (!t.active) return &t;
        if (!best || t.lastSeenMs < best->lastSeenMs) best = &t;
    }
    if (best) {  // the oldest goes (its end is sent first)
        nsrSend(*best, "end", "speech_object", nullptr, "", nullptr, 0, 0, 0, false, 0);
        best->active = false;
    }
    (void)now;
    return best;
}
void nsrBeginSpeech(const nsr::Record& r, uint64_t now) {
    NSRTrackedSpeech* t = nsrFindTrackedSpeech(r.instance);
    if (t) {  // the same instance again (the hook saw a new line on a reused object): the old one ends first
        nsrSend(*t, "end", "speech_object", nullptr, "", nullptr, 0, 0, 0, false, 0);
        t->active = false;
    }
    t = nsrSlot(now);
    *t = NSRTrackedSpeech{};
    t->instanceId = r.instance; t->objectToken = r.objectToken; t->startedMs = now; t->lastSeenMs = now;
    t->voiceHash = r.voiceHash; t->textKey = r.textKey; t->active = true; t->category = nsr::CatUnknown;
    nsrFillIdentity(*t, r);
    char text[nsr::kTextMax]; text[0] = 0;
    const char* tsrc = "";
    if (r.flags & 4) { scpy(text, r.text, sizeof text); tsrc = "memory"; nsrCheckKey(r.textKey, r.text); }
    else if (r.displayMode != 0 && nsrExtractLocalizedText(r.textKey, text, sizeof text)) tsrc = "label";
    if (text[0]) { t->textPublished = true; t->textHash = nsrHash(text); ++g_nsrWithText; }
    ++g_nsrStarts;
    nsrSend(*t, "start", "speech_object", text, tsrc, nullptr, r.speechType, r.displayMode, 0, false, r.pieceCount);
}
void nsrUpdateSpeech(const nsr::Record& r, uint64_t now) {
    NSRTrackedSpeech* t = nsrFindTrackedSpeech(r.instance);
    if (!t) { nsrBeginSpeech(r, now); return; }  // the start fell out (ring full): this is the start now
    t->lastSeenMs = now;
    nsrFillIdentity(*t, r);
    if (!(r.flags & 4)) return;
    uint32_t h = nsrHash(r.text);
    if (t->textPublished && h == t->textHash) { ++g_nsrDupSuppressed; return; }
    nsrCheckKey(r.textKey, r.text);
    if (!t->textPublished) ++g_nsrWithText;
    t->textPublished = true; t->textHash = h;
    ++g_nsrUpdates;
    nsrSend(*t, "update", "speech_object", r.text, "memory", nullptr, r.speechType, r.displayMode, 0, false, r.pieceCount);
}
void nsrEndSpeech(NSRTrackedSpeech* t, bool interrupted) {
    if (!t || !t->active) return;
    ++g_nsrEnds;
    nsrSend(*t, "end", t->subtitleOnly ? "subtitle" : "speech_object", nullptr, "", nullptr, 0, 0, 0, interrupted || t->muted, 0);
    t->active = false;
}
// a subtitle: the line it belongs to (same speaker, started within 2 s, not already showing other words) gets it as
// an update; without one (cutscenes, phone, TV, a line the speech hook didn't see) it is its own occurrence
void nsrOnSubtitleRecord(const nsr::Record& r, uint64_t now) {
    if (nsrIsCutsceneSubtitle(nsr::Category(r.category)) && !g_nsrWantCutscene) return;
    char name[128]; name[0] = 0;
    if (r.nameKey) nsrResolveTextKey(r.nameKey, name, sizeof name);
    uint32_t h = nsrHash(r.text);
    NSRTrackedSpeech* best = nullptr;
    if (r.rawSpeakerId && r.category != nsr::CatMedia)
        for (auto& t : g_nsrTrack)
            if (t.active && !t.subtitleOnly && t.rawSpeakerId == r.rawSpeakerId && now < t.startedMs + 2000 && (!t.textPublished || t.textHash == h) &&
                (!best || t.startedMs > best->startedMs)) best = &t;
    if (best) {
        best->category = r.category;
        nsrFillIdentity(*best, r);
        if (!best->textPublished) ++g_nsrWithText;
        best->textPublished = true; best->textHash = h;
        ++g_nsrUpdates;
        nsrSend(*best, "update", "subtitle", r.text, "subtitle", name, 0, 0, r.durationRaw, false, 0);
        return;
    }
    for (auto& t : g_nsrTrack)  // the same subtitle again (the game re-adds it): one occurrence
        if (t.active && t.subtitleOnly && t.textHash == h && t.rawSpeakerId == r.rawSpeakerId && now < t.startedMs + 15000) { ++g_nsrDupSuppressed; return; }
    NSRTrackedSpeech* t = nsrSlot(now);
    *t = NSRTrackedSpeech{};
    t->instanceId = ++g_nsrOwnInstance; t->startedMs = now; t->lastSeenMs = now; t->active = true; t->subtitleOnly = true;
    t->category = r.category; t->textPublished = true; t->textHash = h;
    if (r.category != nsr::CatMedia) nsrFillIdentity(*t, r);  // TV and radio belong to nobody standing there
    size_t len = size_t(nsr::textLen(r.text));
    uint64_t show = 1500 + uint64_t(len) * 60;
    t->endAtMs = now + (show > 9000 ? 9000 : show);
    ++g_nsrStarts; ++g_nsrWithText;
    nsrSend(*t, "start", "subtitle", r.text, "subtitle", name, 0, 0, r.durationRaw, false, 0);
}

// lines gone quiet: the object stopped being updated without leaving the playing state (destroyed, or the game
// moved on); subtitle-only occurrences end after their reading time
void nsrExpireSpeech(uint64_t now) {
    g_nsrSeen.sweep(now, 1500, [&](uint32_t inst, uint64_t) {
        NSRTrackedSpeech* t = nsrFindTrackedSpeech(inst);
        if (t) nsrEndSpeech(t, false);
    });
    for (auto& t : g_nsrTrack) {
        if (!t.active) continue;
        if (t.subtitleOnly && now >= t.endAtMs) nsrEndSpeech(&t, false);
        else if (!t.subtitleOnly && now > t.lastSeenMs + 20000) nsrEndSpeech(&t, false);  // its end record was lost
    }
}

uint64_t g_nsrDrained, g_nsrStatusAt;
bool g_nsrWanted;
const char* g_nsrWhy = "";
bool g_nsrSpeechHooked, g_nsrSubHooked;
void nsrSendStatus() {
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("nspeechstatus");
    o.kb("supported", g_nsrSpeechHooked || g_nsrSubHooked); o.kb("wanted", g_nsrWanted);
    o.kb("speechHook", g_nsrSpeechOn); o.kb("subtitleHook", g_nsrSubOn); o.kb("voiceTextHook", false);
    o.kb("speechTripped", g_nsrSpeechTrip); o.kb("subtitleTripped", g_nsrSubTrip);
    o.key("why"); o.str(g_nsrWhy);
    uint32_t act = 0; for (auto& t : g_nsrTrack) if (t.active) ++act;
    o.ki("active", act); o.ki("starts", int64_t(g_nsrStarts)); o.ki("updates", int64_t(g_nsrUpdates)); o.ki("ends", int64_t(g_nsrEnds));
    o.ki("withText", int64_t(g_nsrWithText)); o.ki("subtitles", int64_t(g_nsrSubs)); o.ki("modSubtitlesSkipped", int64_t(g_nsrSkippedMod));
    o.ki("dupSuppressed", int64_t(g_nsrDupSuppressed)); o.ki("dropped", int64_t(g_nsrRing.dropped)); o.ki("pending", g_nsrRing.pending());
    o.ki("readFailures", int64_t(g_nsrSpeechFaults + g_nsrSubFaults)); o.ki("speechFaults", g_nsrSpeechFaults); o.ki("subtitleFaults", g_nsrSubFaults);
    o.ki("resolved", int64_t(g_nsrResolved)); o.ki("unresolved", int64_t(g_nsrUnresolved)); o.ki("listeners", int64_t(g_nsrListeners));
    o.ki("keyAgree", g_nsrKeyAgree); o.ki("keyDisagree", g_nsrKeyDisagree); o.kb("keyTrusted", nsrKeyTrusted()); o.kb("labels", g_nGetLabel != 0);
    o.ki("drained", int64_t(g_nsrDrained));
    o.ch('}');
    sendLine();
}
// a breaker that trips is reported once, with why
void nsrValidateRuntimeHealth() {
    if (g_nsrWanted && g_nsrSpeechHooked && !g_nsrSpeechOn && !g_nsrSpeechTrip && g_nsrSpeechFaults >= 16) {
        g_nsrSpeechTrip = true; g_nsrWhy = "the speech hook read bad memory 16 times and switched itself off";
        logLine("ViceNet: NSR speech hook switched off (16 faults)"); nsrSendStatus();
    }
    if (g_nsrWanted && g_nsrSubHooked && !g_nsrSubOn && !g_nsrSubTrip && g_nsrSubFaults >= 16) {
        g_nsrSubTrip = true; g_nsrWhy = "the subtitle hook read bad memory 16 times and switched itself off";
        logLine("ViceNet: NSR subtitle hook switched off (16 faults)"); nsrSendStatus();
    }
}
void nsrDisableFaultingHook() { nsrValidateRuntimeHealth(); }

// the script tick: at most 48 records a frame, so a burst never holds the game up
void nsrDrainRecords(uint64_t now) {
    if (!g_nsrRing.pending()) return;
    nsrRefreshEntityIndex(now);
    nsr::Record r;
    for (int n = 0; n < 48 && g_nsrRing.pop(&r); ++n) {
        ++g_nsrDrained;
        if (r.source == nsr::SrcSubtitle) { nsrOnSubtitleRecord(r, now); continue; }
        if (r.phase == nsr::PhaseStart) nsrBeginSpeech(r, now);
        else if (r.phase == nsr::PhaseUpdate) nsrUpdateSpeech(r, now);
        else if (r.phase == nsr::PhaseEnd) nsrEndSpeech(nsrFindTrackedSpeech(r.instance), false);
    }
}
void nsrTick(uint64_t now) {
    if (!g_nsrWanted || g_pipe == INVALID_HANDLE_VALUE) return;
    nsrDrainRecords(now);
    nsrExpireSpeech(now);
    nsrValidateRuntimeHealth();
    // (2.5.11) the counters every 60 s (every 10 s with diagnostics on): ViceNet.exe logs a line when they moved
    if (now >= g_nsrStatusAt) { g_nsrStatusAt = now + (g_nsrDiag ? 10000 : 60000); nsrSendStatus(); }
}
// the pipe dropped or ViceNet.exe reconnected: nothing of the old session carries over
void nsrResetSession() {
    nsrResetBuffer();
    nsrResetTrackedSpeech();
    nsrClearEntityIndex();
}
