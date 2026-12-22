--!strict
local Kit: any = require("ui_kit_draw")
local Letters: any = require("vicenet_fork_letters")

local LATIN: { [string]: string } = {
    ["«"] = '"', ["»"] = '"', ["„"] = '"', ["№"] = "No.", ["−"] = "-", ["●"] = "-",
}
for pair in string.gmatch("АA БB ВV ГG ДD ЕE ЁYo ЖZh ЗZ ИI ЙY КK ЛL МM НN ОO ПP РR СS ТT УU ФF ХKh ЦTs ЧCh ШSh ЩShch Ъ ЫY Ь ЭE ЮYu ЯYa "
    .. "аa бb вv гg дd еe ёyo жzh зz иi йy кk лl мm нn оo пp рr сs тt уu фf хkh цts чch шsh щshch ъ ыy ь эe юyu яya", "%S+") do
    LATIN[string.sub(pair, 1, 2)] = string.sub(pair, 3)
end

local Text: any = setmetatable({}, { __index = Kit })
local loaded: string? = nil
local told = false

local function picture(): any
    local p = Kit.picture(Letters.file, Letters.name)
    if p ~= nil and p.key == loaded then
        return p
    end
    if p ~= nil then
        local ok, there = pcall(Kit.native_call, "GRAPHICS::_IS_TEXTURE_IN_DICT", "u64,u32->b", p.key, vise.joaat(p.name))
        if not ok or there ~= false then
            loaded = p.key
            return p
        end
    end
    if not told then
        told = true
        local why = "its texture is not in the dictionary"
        if p == nil then
            local _, key, reason = pcall(function()
                return (vise :: any).gameui.picture_load(Letters.file, Letters.name)
            end)
            why = tostring(reason or key)
        end
        vise.log("ViceNet phone: no Cyrillic letters: " .. why)
    end
    return nil
end

local function latin(v: any): any
    if type(v) == "string" then
        return (string.gsub(v, "[\194-\244][\128-\191]*", LATIN))
    elseif type(v) ~= "table" then
        return v
    end
    local out = {}
    for k, x in v do
        out[k] = latin(x)
    end
    return out
end

--- The page v as it can be drawn: "● " before the picked suggestion, and in Latin letters where the letter picture does not load.
function Text.view(v: any): any
    local page = table.clone(v)
    page.items = table.clone(v.items)
    for i, it in page.items do
        if it.k == "S" then
            local picked = table.clone(it)
            picked.a = "● " .. it.a
            page.items[i] = picked
        end
    end
    return if picture() == nil then latin(page) else page
end

--- The letter in a contact's circle: the first letter or digit of the name, or "".
function Text.initial(name: string): string
    for ch in string.gmatch(name, "[%w\208\209][\128-\191]*") do
        if #ch == 1 or Letters.bold.glyphs[ch] ~= nil then
            return string.upper(ch)
        end
    end
    return ""
end

local function walk(s: string, size: number, face: any, run: (string, number) -> (), letter: ({ number }, number, number) -> ()): number
    local font = if face == "bold" then Letters.bold else Letters.plain
    local scale = Kit.cap_height(size, face) / font.cap
    local x, from = 0, 1
    local function flush(to: number)
        if to >= from then
            local part = string.sub(s, from, to)
            run(part, x)
            x += Kit.measure(part, size, face)
        end
    end
    for at, ch in string.gmatch(s, "()([\194-\244][\128-\191]*)") do
        local start = (at :: any) :: number
        local g = font.glyphs[ch]
        if g ~= nil then
            flush(start - 1)
            letter(g, x, scale)
            x += g[7] * scale
            from = start + #ch
        end
    end
    flush(#s)
    return x
end

local function nothing() end

--- The width of one line, the letters of the picture included.
function Text.measure(s: string, size: number, face: any): number
    return walk(s, size, face, nothing, nothing)
end

--- One line of text whose capitals start at y. opts: size, color, face, align and capline, which must be true.
function Text.text(s: string, x: number, y: number, opts: any)
    local o = table.clone(opts)
    o.align = nil
    if opts.align == "center" then
        x -= Text.measure(s, o.size, o.face) / 2
    elseif opts.align == "right" then
        x -= Text.measure(s, o.size, o.face)
    end
    local p = picture()
    if p == nil then
        Kit.text(latin(s), x, y, o)
        return
    end
    walk(s, o.size, o.face, function(part, at)
        Kit.text(part, x + at, y, o)
    end, function(g, at, scale)
        Kit.image(p, x + at + g[5] * scale, y + g[6] * scale, g[3] * scale, g[4] * scale, o.color,
            { g[1] / Letters.width, g[2] / Letters.height, (g[1] + g[3]) / Letters.width, (g[2] + g[4]) / Letters.height })
    end)
end

return Text
