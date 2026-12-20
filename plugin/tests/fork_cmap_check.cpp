#include <cstdio>
#include <fstream>
#include <iterator>
#include <span>
#include <vector>

#include "vise/overlay_asset_validation.hpp"
#define STB_TRUETYPE_IMPLEMENTATION
#include "imstb_truetype.h"
#include "../src/fork_cmap.h"

static int failures = 0;

static void expect(bool ok, const char* what) {
    std::printf("%s %s\n", ok ? "ok  " : "FAIL", what);
    if (!ok) ++failures;
}

static std::vector<uint8_t> remapped(std::vector<uint8_t> font, size_t& size) {
    std::vector<uint16_t> map(0x10000);
    size_t n = font.size();
    font.resize(n + 0x20000);
    size = forkcmap::remap(font.data(), n, font.size(), map.data());
    font.resize(size);
    return font;
}

static void test_FONT_1(const std::vector<uint8_t>& src) {
    size_t size = 0;
    std::vector<uint8_t> out = remapped(src, size);
    expect(size > src.size(), "FONT-1: the writer appends a cmap table");
    if (!size) return;
    expect(vise::core::inspect_sfnt_font_header(std::span<const uint8_t>(out.data(), out.size())), "FONT-1: the copy passes inspect_sfnt_font_header");
    stbtt_fontinfo a, b;
    expect(stbtt_InitFont(&a, src.data(), 0) == 1, "FONT-1: imstb_truetype opens the source font");
    expect(stbtt_InitFont(&b, out.data(), 0) == 1, "FONT-1: imstb_truetype opens the copy");
    int zhe = stbtt_FindGlyphIndex(&a, 0x416);
    expect(zhe != 0 && stbtt_FindGlyphIndex(&b, 0xC6) == zhe, "FONT-1: U+00C6 draws the glyph of U+0416");
    expect(stbtt_FindGlyphIndex(&b, 0x41) == stbtt_FindGlyphIndex(&a, 0x41) && stbtt_FindGlyphIndex(&a, 0x41) != 0, "FONT-1: U+0041 draws the glyph of A");
    expect(stbtt_FindGlyphIndex(&b, 0xA8) == stbtt_FindGlyphIndex(&a, 0x401), "FONT-1: U+00A8 draws the glyph of U+0401");
    expect(stbtt_FindGlyphIndex(&b, 0xB8) == stbtt_FindGlyphIndex(&a, 0x451), "FONT-1: U+00B8 draws the glyph of U+0451");
    bool all = true;
    for (int cp = 0x410; cp <= 0x44F; ++cp)
        if (stbtt_FindGlyphIndex(&b, 0xC0 + cp - 0x410) != stbtt_FindGlyphIndex(&a, cp)) all = false;
    expect(all, "FONT-1: U+00C0..U+00FF draw the glyphs of U+0410..U+044F");
    bool kept = true;
    for (int cp = 0; cp < 0xFFFF; ++cp) {
        if ((cp >= 0xC0 && cp <= 0xFF) || cp == 0xA8 || cp == 0xB8) continue;
        if (stbtt_FindGlyphIndex(&b, cp) != stbtt_FindGlyphIndex(&a, cp)) { kept = false; break; }
    }
    expect(kept, "FONT-1: every other BMP code point keeps its source glyph");
    int w = 0, h = 0;
    unsigned char* bmp = stbtt_GetCodepointBitmap(&b, 0, stbtt_ScaleForPixelHeight(&b, 32), 0xC6, &w, &h, nullptr, nullptr);
    expect(bmp != nullptr && w > 0 && h > 0, "FONT-1: U+00C6 rasterizes");
    stbtt_FreeBitmap(bmp, nullptr);
}

static size_t format4At(const std::vector<uint8_t>& f) {
    const uint8_t* d = f.data();
    for (size_t i = 0; i < forkcmap::rd16(d + 4); ++i) {
        const uint8_t* r = d + 12 + i * 16;
        if (forkcmap::rd32(r) != 0x636D6170u) continue;
        size_t c = forkcmap::rd32(r + 8);
        for (size_t k = 0; k < forkcmap::rd16(d + c + 2); ++k) {
            const uint8_t* e = d + c + 4 + k * 8;
            size_t o = c + forkcmap::rd32(e + 4);
            if (forkcmap::rd16(e) == 3 && forkcmap::rd16(e + 2) == 1 && forkcmap::rd16(d + o) == 4) return o;
        }
    }
    return 0;
}

static void test_FONT_1_refusals(const std::vector<uint8_t>& src) {
    size_t size = 1;
    remapped(std::vector<uint8_t>(src.begin(), src.begin() + 40), size);
    expect(size == 0, "FONT-1: a cut font gets no copy");
    std::vector<uint8_t> bad = src;
    for (size_t i = 0; i < forkcmap::rd16(bad.data() + 4); ++i)
        if (forkcmap::rd32(bad.data() + 12 + i * 16) == 0x636D6170u) forkcmap::wr32(bad.data() + 12 + i * 16, 0x786D6170u);
    remapped(bad, size);
    expect(size == 0, "FONT-1: a font with no cmap gets no copy");
    size_t sub = format4At(src);
    expect(sub != 0, "FONT-1: the source font has a (3,1) format-4 subtable");
    if (sub) {
        std::vector<uint8_t> wide = src;
        forkcmap::wr16(wide.data() + sub + 6, 0xFFFE);
        remapped(wide, size);
        expect(size == 0, "FONT-1: a segment count past the subtable gets no copy");
        std::vector<uint8_t> far = src;
        size_t seg = forkcmap::rd16(far.data() + sub + 6) / 2;
        for (size_t i = 0; i < seg; ++i) forkcmap::wr16(far.data() + sub + 16 + seg * 6 + i * 2, 0xFFFE);
        remapped(far, size);
        expect(size == 0, "FONT-1: glyph offsets past the subtable get no copy");
    }
    std::vector<uint16_t> map(0x10000);
    std::vector<uint8_t> tight = src;
    expect(forkcmap::remap(tight.data(), tight.size(), tight.size(), map.data()) == 0, "FONT-1: no room after the font gets no copy");
}

int main(int argc, char** argv) {
    if (argc < 2) { std::fprintf(stderr, "usage: fork_cmap_check <font.ttf>\n"); return 2; }
    std::ifstream in(argv[1], std::ios::binary);
    std::vector<uint8_t> src((std::istreambuf_iterator<char>(in)), std::istreambuf_iterator<char>());
    if (src.size() < 64) { std::fprintf(stderr, "can't read %s\n", argv[1]); return 2; }
    test_FONT_1(src);
    test_FONT_1_refusals(src);
    std::printf("%s\n", failures ? "FONT-1 failed" : "FONT-1 passed");
    return failures ? 1 : 0;
}
