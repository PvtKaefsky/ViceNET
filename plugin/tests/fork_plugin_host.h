#include "../src/vicenet.cpp"
#include <stdio.h>
#include <sys/mman.h>

struct Call { uint64_t id; uint64_t args[16]; uint32_t n; };
Call g_calls[20000]; int g_callN;
uint64_t (*g_sim)(uint64_t id, const uint64_t* args, uint64_t* returns);
uint64_t g_clock = 100000;
char g_log[1 << 16]; size_t g_logN;
char g_sent[1 << 20]; size_t g_sentN;
bool g_focus = true, g_capsOn, g_held[256];
uint32_t g_layoutRu, g_forwarded, g_layoutPosts;
const char *g_languageHotkey, *g_hotkey;
KBDLLHOOKSTRUCT g_lastForwarded;
int g_failures;

#define CHECK(id, cond) do { if (cond) printf("%s -> pass: %s\n", id, #cond); else { printf("%s -> fail: %s (%s)\n", id, #cond, __func__); ++g_failures; } } while (0)

Entity ent(uint64_t n) { Entity e; e.a = 0x5A5A000000000000ull + n; e.b = 0xC3C3000000000000ull + n; return e; }
bool isEnt(const uint64_t* args, const Entity& e) { return args[0] == e.a && args[1] == e.b; }
int calls(uint64_t id) { int n = 0; for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == id; return n; }
bool sentHas(const char* what) { for (size_t i = 0; i < g_sentN; ++i) if (sstarts(g_sent + i, what)) return true; return false; }
bool logHas(const char* what) { for (size_t i = 0; i < g_logN; ++i) if (sstarts(g_log + i, what)) return true; return false; }
void line(const char* text) { char buf[4096]; scpy(buf, text, sizeof buf); handleLine(buf); }

void VISE_CALL hostLogStub(void*, vise_log_level_t, vise_str_view_t m) {
    if (g_logN + m.len + 2 > sizeof g_log) g_logN = 0;
    memcpy(g_log + g_logN, m.data, m.len); g_logN += m.len; g_log[g_logN++] = '\n'; g_log[g_logN] = 0;
}
vise_status_t VISE_CALL hostNative(void*, uint64_t id, vise_native_ctx_v1* c) {
    if (g_callN < 20000) {
        Call& k = g_calls[g_callN++];
        k.id = id; k.n = c->arg_count;
        for (int i = 0; i < 16; ++i) k.args[i] = i < int(c->arg_count) ? c->args[i] : 0;
    }
    c->returns[0] = id == N_FADED_IN ? 1 : id == N_GAME_TIMER ? g_clock : g_sim ? g_sim(id, c->args, c->returns) : 0;
    return VISE_OK;
}
vise_status_t VISE_CALL hostName(void*, vise_str_view_t name, uint64_t* out) {
    *out = 0;
    static const struct { const char* name; uint64_t id; } names[] = {
        {"VISE::_CREATE_VEHICLE", 0xF001}, {"STREAMING::REQUEST_MODEL", 0xF002},
        {"STREAMING::HAS_MODEL_LOADED", 0xF003}, {"STREAMING::SET_MODEL_AS_NO_LONGER_NEEDED", 0xF004}};
    for (auto& k : names) if (slen(k.name) == name.len && !__builtin_memcmp(k.name, name.data, name.len)) *out = k.id;
    return *out ? VISE_OK : VISE_ERR_NOT_FOUND;
}
vise_status_t VISE_CALL hostCap(void*, vise_str_view_t, int32_t* present) { *present = 0; return VISE_OK; }
vise_host_api_v1 g_api;

void hostStart(uint64_t (*sim)(uint64_t, const uint64_t*, uint64_t*)) {
    setvbuf(stdout, nullptr, _IONBF, 0);
    g_api.size = sizeof g_api; g_api.abi_major = 1; g_api.abi_minor = 1;
    g_api.log = hostLogStub; g_api.invoke_native = hostNative; g_api.resolve_native_name = hostName; g_api.query_capability = hostCap;
    g_host = &g_api; g_sim = sim; g_pipe = HANDLE(1);
    g_running = g_wasReady = true; g_readySince = 1;
}
void frames(uint64_t ms) { for (uint64_t t = 0; t < ms; t += 250) { g_clock += 250; frameTick(); } }

extern "C" {
uint64_t GetTickCount64() { return g_clock; }
void* GetForegroundWindow() { return reinterpret_cast<void*>(1); }
DWORD GetCurrentProcessId() { return 7; }
DWORD GetWindowThreadProcessId(void*, DWORD* pid) { if (pid) *pid = g_focus ? 7 : 8; return 1; }
short GetKeyState(int vk) { return vk == 0x14 && g_capsOn ? 1 : 0; }
short GetAsyncKeyState(int vk) { return g_held[vk & 0xFF] ? short(0x8000) : 0; }
void* GetKeyboardLayout(DWORD) { return reinterpret_cast<void*>(uintptr_t(g_layoutRu ? 0x0419 : 0x0409)); }
int ToUnicodeEx(UINT vk, UINT, const BYTE* ks, WCHAR* w, int, UINT, void* layout) {
    if (vk == 0x20) { w[0] = L' '; return 1; }
    if (vk < 'A' || vk > 'Z') return 0;
    bool upper = ((ks[0x10] & 0x80) != 0) != ((ks[0x14] & 1) != 0);
    bool ru = uintptr_t(layout) == 0x0419;
    w[0] = WCHAR(ru ? (upper ? 0x410 : 0x430) + int(vk - 'A') : (upper ? vk : vk + 32));
    return 1;
}
intptr_t_ CallNextHookEx(void*, int, uintptr_t wp, intptr_t_ lp) {
    const KBDLLHOOKSTRUCT* k = reinterpret_cast<const KBDLLHOOKSTRUCT*>(lp);
    bool down = wp == 0x0100 || wp == 0x0104;
    g_held[k->vkCode & 0xFF] = down;
    if (down && ((g_held[0xA2] && g_held[0xA0]) || (g_held[0x5B] && k->vkCode == 0x20))) g_layoutRu ^= 1;
    ++g_forwarded; g_lastForwarded = *k;
    return 0;
}
SIZE_T VirtualQuery(LPCVOID p, MEMORY_BASIC_INFORMATION* mi, SIZE_T) {
    void* page = reinterpret_cast<void*>(uintptr_t(p) & ~uintptr_t(0xFFF));
    if (msync(page, 0x1000, MS_ASYNC)) return 0;
    *mi = MEMORY_BASIC_INFORMATION{};
    mi->BaseAddress = page; mi->RegionSize = 0x1000; mi->State = MEM_COMMIT; mi->Protect = 4;
    return sizeof *mi;
}
BOOL WriteFile(HANDLE, const void* data, DWORD n, DWORD* written, void*) {
    if (g_sentN + n + 1 > sizeof g_sent) g_sentN = 0;
    memcpy(g_sent + g_sentN, data, n); g_sentN += n; g_sent[g_sentN] = 0;
    if (written) *written = n;
    return TRUE;
}
HANDLE CreateFileA(LPCSTR, DWORD, DWORD, void*, DWORD, DWORD, HANDLE) { return INVALID_HANDLE_VALUE; }
DWORD GetFileAttributesA(LPCSTR) { return INVALID_FILE_ATTRIBUTES; }
BOOL CloseHandle(HANDLE) { return TRUE; }
BOOL CopyFileA(LPCSTR, LPCSTR, BOOL) { return FALSE; }
BOOL CreateDirectoryA(LPCSTR, void*) { return FALSE; }
HANDLE CreateFileMappingA(HANDLE, void*, DWORD, DWORD, DWORD, LPCSTR) { return nullptr; }
BOOL CreateProcessA(LPCSTR, LPSTR, void*, void*, BOOL, DWORD, void*, LPCSTR, STARTUPINFOA*, PROCESS_INFORMATION*) { return FALSE; }
HANDLE CreateThread(void*, SIZE_T, THREADPROC_, LPVOID, DWORD, DWORD*) { return nullptr; }
BOOL DisableThreadLibraryCalls(HMODULE) { return TRUE; }
DWORD GetCurrentThreadId() { return 1; }
DWORD GetLastError() { return 0; }
BOOL GetMessageW(MSG*, void*, UINT, UINT) { return FALSE; }
DWORD GetModuleFileNameA(HMODULE, LPSTR, DWORD) { return 0; }
HMODULE GetModuleHandleA(LPCSTR) { return nullptr; }
LONG hostRegGet(void* root, LPCSTR path, LPCSTR name, DWORD, DWORD*, void* out, DWORD*) {
    const char* v = uintptr_t(root) == 0xFFFFFFFF80000001ull && sstarts(path, "Keyboard Layout\\Toggle")
        ? sstarts(name, "Language Hotkey") ? g_languageHotkey : sstarts(name, "Hotkey") ? g_hotkey : nullptr : nullptr;
    if (!v) return 2;
    scpy(static_cast<char*>(out), v, 8);
    return 0;
}
void* GetProcAddress(HMODULE, LPCSTR name) { return sstarts(name, "RegGetValueA") ? reinterpret_cast<void*>(&hostRegGet) : nullptr; }
UINT GetWindowsDirectoryA(char*, UINT) { return 0; }
HMODULE LoadLibraryA(const char*) { return nullptr; }
void* MapViewOfFile(HANDLE, DWORD, DWORD, DWORD, size_t) { return nullptr; }
UINT MapVirtualKeyA(UINT, UINT) { return 0; }
BOOL PeekNamedPipe(HANDLE, void*, DWORD, DWORD*, DWORD* avail, DWORD*) { if (avail) *avail = 0; return TRUE; }
int GetKeyboardLayoutList(int, void** all) { all[0] = reinterpret_cast<void*>(0x0409); all[1] = reinterpret_cast<void*>(0x0419); return 2; }
BOOL PostMessageW(void* w, UINT msg, uint64_t, int64_t layout) {
    if (w == GetForegroundWindow() && msg == 0x0050) { ++g_layoutPosts; g_layoutRu = layout == 0x0419; }
    return TRUE;
}
BOOL PostThreadMessageW(DWORD, UINT, uint64_t, int64_t) { return TRUE; }
BOOL ReadFile(HANDLE, void*, DWORD, DWORD* n, void*) { if (n) *n = 0; return FALSE; }
void ReleaseSRWLockShared(void*) {}
UINT SendInput(UINT, INPUT_* in, int) {
    KBDLLHOOKSTRUCT k{};
    k.vkCode = in->ki.wVk; k.flags = 0x10;
    llKeyProc(0, in->ki.dwFlags & 2 ? 0x0101 : 0x0100, reinterpret_cast<intptr_t>(&k));
    return 1;
}
BOOL SetNamedPipeHandleState(HANDLE, DWORD*, DWORD*, DWORD*) { return TRUE; }
void* SetWindowsHookExW(int, HOOKPROC_, HMODULE, DWORD) { return nullptr; }
unsigned char TryAcquireSRWLockShared(void*) { return 0; }
BOOL UnhookWindowsHookEx(void*) { return TRUE; }
unsigned long long vnGs(unsigned long) { return 0; }
}
