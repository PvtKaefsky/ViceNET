// (2.5.10) Native Speech Recognition: the capture ring and the plain-data helpers the hooks use.
// No game calls, no allocation, no locks: the hooks write records here and return to the game at once; the script
// tick reads them (native_speech.h). Plain C++ so the unit test (plugin/tests/native_speech_test.cpp) builds it.
#pragma once
#include <cstdint>
#include <cstring>

namespace nsr {

enum Phase : uint8_t { PhaseStart = 1, PhaseUpdate = 2, PhaseEnd = 3 };
enum Source : uint8_t { SrcSpeechObject = 1, SrcSubtitle = 2, SrcVoiceText = 3 };
enum Category : uint8_t { CatUnknown = 0, CatAmbient = 1, CatScripted = 2, CatCutscene = 3, CatMedia = 4, CatViceNet = 5 };

constexpr uint32_t kInvalidId = 0x1FFFFu;  // the game's "nobody" (low 17 bits all set)
constexpr uint32_t kPedType = 3u;          // ECS id bits 17..21: 3 = a ped
constexpr int kTextMax = 600;

inline int textLen(const char* s) { int n = 0; while (s[n]) ++n; return n; }
inline bool textEq(const char* a, const char* b) { while (*a && *a == *b) { ++a; ++b; } return *a == *b; }
inline bool validRawId(uint32_t id) { return id != 0 && (id & 0x1FFFFu) != 0x1FFFFu; }
inline uint32_t rawIdType(uint32_t id) { return (id >> 17) & 0x1Fu; }

// One capture, copied while the game's data was valid. Never a pointer to be read later: objectToken is only
// compared (the same speech object again), never dereferenced.
struct Record {
    uint64_t objectToken;
    uint64_t timestampMs;
    uint64_t caller;        // subtitles: the calling code's RVA (0: outside the game)
    uint32_t rawSpeakerId;
    uint32_t rawListenerId;
    uint32_t voiceHash;
    uint32_t textKey;
    uint32_t speechType;
    uint32_t displayMode;
    uint32_t nameKey;       // subtitles: the speaker's name as a text key
    uint32_t durationRaw;   // subtitles: +0x48 as read (units unverified: see native_speech.h)
    uint32_t pieceCount;
    uint32_t instance;      // the occurrence on this object (SeenTable): a reused object is a new line
    uint8_t phase;
    uint8_t source;
    uint8_t category;
    uint8_t flags;          // bit0 speaker, bit1 listener, bit2 text
    char text[kTextMax];
};

// Bounded multi-producer / single-consumer ring (per-slot sequence numbers, D. Vyukov's bounded queue): a full ring
// drops the record and counts it; nobody ever waits. A slot's sequence is stored relative to its index (stored =
// seq - index), so the zero-filled global is already a valid empty ring: no reset is needed before the hooks run
// (2.5.10 needed one it never got, and dropped every line after the first).
template <uint32_t N>
struct Ring {
    static_assert((N & (N - 1)) == 0, "power of two");
    struct Slot { volatile uint32_t rel; Record r; };
    Slot slots[N];
    volatile uint32_t w, r;
    volatile uint64_t dropped, pushed;
    // only while nothing pushes (tests)
    void reset() {
        for (uint32_t i = 0; i < N; ++i) __atomic_store_n(&slots[i].rel, 0u, __ATOMIC_RELAXED);
        __atomic_store_n(&w, 0u, __ATOMIC_RELAXED);
        __atomic_store_n(&r, 0u, __ATOMIC_RELAXED);
        __atomic_thread_fence(__ATOMIC_RELEASE);
    }
    bool push(const Record& x) {
        uint32_t pos = __atomic_load_n(&w, __ATOMIC_RELAXED);
        for (int guard = 0; guard < 64; ++guard) {
            uint32_t idx = pos & (N - 1);
            Slot& s = slots[idx];
            uint32_t seq = __atomic_load_n(&s.rel, __ATOMIC_ACQUIRE) + idx;
            int32_t dif = int32_t(seq - pos);
            if (dif == 0) {
                if (__atomic_compare_exchange_n(&w, &pos, pos + 1, true, __ATOMIC_RELAXED, __ATOMIC_RELAXED)) {
                    std::memcpy(&s.r, &x, sizeof(Record));
                    __atomic_store_n(&s.rel, pos + 1 - idx, __ATOMIC_RELEASE);
                    __atomic_fetch_add(&pushed, 1ull, __ATOMIC_RELAXED);
                    return true;
                }
            } else if (dif < 0) {
                break;  // full
            } else {
                pos = __atomic_load_n(&w, __ATOMIC_RELAXED);
            }
        }
        __atomic_fetch_add(&dropped, 1ull, __ATOMIC_RELAXED);
        return false;
    }
    bool pop(Record* out) {
        uint32_t pos = r;
        uint32_t idx = pos & (N - 1);
        Slot& s = slots[idx];
        uint32_t seq = __atomic_load_n(&s.rel, __ATOMIC_ACQUIRE) + idx;
        if (int32_t(seq - (pos + 1)) != 0) return false;
        std::memcpy(out, &s.r, sizeof(Record));
        __atomic_store_n(&s.rel, pos + N - idx, __ATOMIC_RELEASE);
        r = pos + 1;
        return true;
    }
    uint32_t pending() const { return __atomic_load_n(&w, __ATOMIC_RELAXED) - r; }
};

// A game string (issue #183): 16 bytes. Heap form: a pointer (+0) and a u16 length (+8). Inline form (top bit of
// byte +0xF set): the text itself, at most 15 bytes, in the 16 bytes. The two are decoded separately: inline text
// ends at a NUL or byte 15, whatever byte 15 holds; heap text takes its length from +8 (the copy stops early at a
// NUL). `hdr` is a copy of the 16 bytes already made under a guard (native_speech.h).
struct GameStr { bool inl; uint64_t ptr; int len; };
inline GameStr decodeGameString(const uint8_t* hdr) {
    GameStr g{false, 0, 0};
    if (hdr[15] & 0x80) {
        g.inl = true;
        while (g.len < 15 && hdr[g.len]) ++g.len;
        return g;
    }
    uint16_t len = 0;
    std::memcpy(&g.ptr, hdr, 8);
    std::memcpy(&len, hdr + 8, 2);
    if (g.ptr < 0x10000ull || g.ptr >= 0x800000000000ull) { g.ptr = 0; return g; }  // not a user-mode address
    g.len = len < kTextMax ? int(len) : kTextMax;
    return g;
}
// Appends n bytes of text (a piece) to out (cap incl. NUL), a space between pieces; control bytes become spaces,
// a NUL ends it. Returns bytes appended.
inline int appendPiece(char* out, int cap, const char* src, int n) {
    int have = textLen(out);
    if (have >= cap - 1 || n <= 0) return 0;
    int m = 0;
    while (m < n && src[m]) ++m;
    if (m <= 0) return 0;
    if (have > 0 && out[have - 1] != ' ' && have < cap - 2) { out[have++] = ' '; out[have] = 0; }
    int k = 0;
    for (; k < m && have + k < cap - 1; ++k) {
        unsigned char c = (unsigned char)src[k];
        out[have + k] = (c < 0x20) ? ' ' : char(c);
    }
    out[have + k] = 0;
    return k;
}

// The game's formatting: everything between ~ signs (colours, tones, pauses) goes; spaces folded.
inline void cleanText(char* s) {
    char* o = s;
    bool in = false, sp = true;
    for (char* p = s; *p; ++p) {
        if (*p == '~') { in = !in; continue; }
        if (in) continue;
        bool isSp = *p == ' ' || *p == '\t' || *p == '\n' || *p == '\r';
        if (isSp) { if (!sp) { *o++ = ' '; sp = true; } continue; }
        *o++ = *p; sp = false;
    }
    if (o > s && o[-1] == ' ') --o;
    *o = 0;
}

// The subtitle's source from its caller's RVA (issue #183's ranges, build 1.0.2.1). hasPedOrName: a speaker ped
// or a speaker name on the record (timed scenes without either are TV, radio or songs).
inline Category classifyCaller(uint64_t rva, bool inGame, bool hasPedOrName) {
    if (!inGame) return CatViceNet;  // outside the game's code: a mod (ViceNet's own subtitles among them)
    if (rva >= 0x02A90DF0ull && rva <= 0x02A91770ull) return CatAmbient;
    if (rva >= 0x04C9EDB0ull && rva < 0x04C9EDB0ull + 0x1000ull) return CatCutscene;
    if (rva >= 0x03A17450ull && rva <= 0x03A17710ull) return hasPedOrName ? CatScripted : CatMedia;
    return CatUnknown;
}

// Hook-side "seen" table: one entry per speech object while it plays, so a line is sent when it starts and again
// only when its words first appear, not every frame. Entries are claimed by compare-and-swap (the hook may run on
// more than one thread); the script tick ends the ones not seen for a while.
struct Seen {
    volatile uint64_t token;  // the speech object (compared only)
    volatile uint32_t voice, key;
    volatile uint64_t lastMs, startMs;
    volatile uint32_t instance;
    volatile uint8_t hasText, ended;
};
template <uint32_t N>
struct SeenTable {
    Seen e[N];
    volatile uint32_t nextInstance;
    void reset() { std::memset((void*)e, 0, sizeof e); nextInstance = 0; }
    // 0: already known (text state unchanged), 1: a new line on this object, 2: words appeared now
    int observe(uint64_t token, uint32_t voice, uint32_t key, bool text, uint64_t now, uint32_t* instance) {
        Seen* free_ = nullptr;
        for (uint32_t i = 0; i < N; ++i) {
            Seen& s = e[i];
            uint64_t t = __atomic_load_n(&s.token, __ATOMIC_ACQUIRE);
            if (t == token) {
                if (s.voice != voice || s.key != key || s.ended) {  // the object was reused: a new line
                    s.voice = voice; s.key = key; s.hasText = text ? 1 : 0; s.ended = 0;
                    s.startMs = now; s.lastMs = now;
                    s.instance = __atomic_add_fetch(&nextInstance, 1u, __ATOMIC_RELAXED);
                    *instance = s.instance;
                    return 1;
                }
                __atomic_store_n(&s.lastMs, now, __ATOMIC_RELAXED);
                *instance = s.instance;
                if (text && !s.hasText) { s.hasText = 1; return 2; }
                return 0;
            }
            if (!t && !free_) free_ = &s;
        }
        if (!free_) return -1;  // full: not tracked (dropped)
        uint64_t zero = 0;
        if (!__atomic_compare_exchange_n(&free_->token, &zero, token, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED)) return -1;
        free_->voice = voice; free_->key = key; free_->hasText = text ? 1 : 0; free_->ended = 0;
        free_->startMs = now; free_->lastMs = now;
        free_->instance = __atomic_add_fetch(&nextInstance, 1u, __ATOMIC_RELAXED);
        *instance = free_->instance;
        return 1;
    }
    // the object left the playing state: its line is over. true (with the instance) the first time only.
    bool end(uint64_t token, uint32_t* instance) {
        for (uint32_t i = 0; i < N; ++i) {
            Seen& s = e[i];
            if (__atomic_load_n(&s.token, __ATOMIC_ACQUIRE) != token) continue;
            if (s.ended) return false;
            s.ended = 1;
            *instance = s.instance;
            return true;
        }
        return false;
    }
    // the script tick: entries ended or not seen for `idleMs` are let go; each line still running but gone quiet
    // (the object destroyed without leaving the playing state) is reported once through `fn(instance, token)`.
    template <class F>
    void sweep(uint64_t now, uint64_t idleMs, F fn) {
        for (uint32_t i = 0; i < N; ++i) {
            Seen& s = e[i];
            uint64_t t = __atomic_load_n(&s.token, __ATOMIC_ACQUIRE);
            if (!t) continue;
            uint64_t last = __atomic_load_n(&s.lastMs, __ATOMIC_RELAXED);
            if (now < last + idleMs) continue;
            if (!s.ended) fn(s.instance, t);
            __atomic_compare_exchange_n(&s.token, &t, 0ull, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED);
        }
    }
    uint32_t active() const {
        uint32_t n = 0;
        for (uint32_t i = 0; i < N; ++i) if (e[i].token && !e[i].ended) ++n;
        return n;
    }
};

}  // namespace nsr
