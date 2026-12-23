#include "Luau/Ast.h"
#include "Luau/Parser.h"
#include "lua.h"
#include "luacode.h"
#include "lualib.h"

#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <iterator>
#include <set>
#include <string>

static const std::set<std::string> forbidden = {"utf8", "os", "io", "debug", "coroutine", "loadfile", "dofile", "print"};

static const char* stubs = R"(
local function stub()
  return setmetatable({}, {
    __index = function(t, k) local v = stub(); rawset(t, k, v); return v end,
    __call = function() return nil end,
  })
end
vise = stub()
WAIT = function() end
require = function(name) error("module " .. tostring(name) .. " not found", 2) end
)";

struct GlobalUses : Luau::AstVisitor
{
    const char* chunk;
    int found = 0;
    bool visit(Luau::AstExprGlobal* node) override
    {
        if (forbidden.count(node->name.value))
        {
            std::printf("%s:%d: uses the global %s, which VISE does not provide\n", chunk, node->location.begin.line + 1, node->name.value);
            found++;
        }
        return true;
    }
};

static int removedPrint(lua_State* L)
{
    luaL_errorL(L, "print is not available in VISE Luau; use vise.log(message)");
}

static int steps = 0;

static void countStep(lua_State* L, int gc)
{
    if (gc < 0 && ++steps >= 120000)
        luaL_errorL(L, "a callback ran past 120000 steps");
}

static int countSteps(lua_State* L)
{
    luaL_checktype(L, 1, LUA_TFUNCTION);
    steps = 0;
    lua_callbacks(L)->interrupt = countStep;
    int status = lua_pcall(L, lua_gettop(L) - 1, LUA_MULTRET, 0);
    lua_callbacks(L)->interrupt = nullptr;
    if (status != LUA_OK)
        lua_error(L);
    return lua_gettop(L);
}

static void openLibrary(lua_State* L, const char* name, lua_CFunction loader)
{
    lua_pushcfunction(L, loader, name);
    lua_pushstring(L, name);
    lua_call(L, 1, 0);
}

static bool readFile(const char* path, std::string& out)
{
    std::ifstream f(path, std::ios::binary);
    if (!f)
        return false;
    out.assign(std::istreambuf_iterator<char>(f), std::istreambuf_iterator<char>());
    return true;
}

static bool load(lua_State* L, const std::string& name, const std::string& source)
{
    size_t size = 0;
    char* bytecode = luau_compile(source.data(), source.size(), nullptr, &size);
    int status = luau_load(L, name.c_str(), bytecode, size, 0);
    std::free(bytecode);
    return status == LUA_OK;
}

static std::string relocate(std::string message, const std::string& chunk, int scriptLines, const std::string& testChunk)
{
    std::string prefix = chunk + ":";
    if (testChunk.empty() || message.compare(0, prefix.size(), prefix) != 0)
        return message;
    int line = std::atoi(message.c_str() + prefix.size());
    if (line <= scriptLines)
        return message;
    size_t rest = message.find(':', prefix.size());
    if (rest == std::string::npos)
        return message;
    return testChunk + ":" + std::to_string(line - scriptLines) + message.substr(rest);
}

int main(int argc, char** argv)
{
    if (argc != 3 && argc != 4)
    {
        std::fprintf(stderr, "usage: luau_load <chunk name> <script> [<test>]\n");
        return 2;
    }
    std::string chunk = argv[1], script, test, testChunk;
    if (!readFile(argv[2], script) || (argc == 4 && !readFile(argv[3], test)))
    {
        std::printf("%s: cannot read %s\n", chunk.c_str(), argc == 4 ? argv[3] : argv[2]);
        return 1;
    }

    Luau::Allocator allocator;
    Luau::AstNameTable names(allocator);
    Luau::ParseResult parsed = Luau::Parser::parse(script.data(), script.size(), names, allocator);
    for (const Luau::ParseError& e : parsed.errors)
        std::printf("%s:%d: %s\n", chunk.c_str(), e.getLocation().begin.line + 1, e.getMessage().c_str());
    GlobalUses uses;
    uses.chunk = chunk.c_str();
    if (parsed.root)
        parsed.root->visit(&uses);

    int scriptLines = 0;
    for (char c : script)
        scriptLines += c == '\n';
    if (!script.empty() && script.back() != '\n')
    {
        script += '\n';
        scriptLines++;
    }
    if (argc == 4)
    {
        testChunk = argv[3];
        size_t slash = testChunk.find_last_of('/');
        if (slash != std::string::npos)
            testChunk = testChunk.substr(slash + 1);
    }

    lua_State* L = luaL_newstate();
    if (!L)
        return 1;
    openLibrary(L, "", luaopen_base);
    lua_pushcfunction(L, removedPrint, "print");
    lua_setglobal(L, "print");
    lua_pushcfunction(L, countSteps, "count_steps");
    lua_setglobal(L, "count_steps");
    openLibrary(L, LUA_MATHLIBNAME, luaopen_math);
    openLibrary(L, LUA_STRLIBNAME, luaopen_string);
    openLibrary(L, LUA_TABLIBNAME, luaopen_table);
    openLibrary(L, LUA_BITLIBNAME, luaopen_bit32);
    openLibrary(L, LUA_BUFFERLIBNAME, luaopen_buffer);
    luaL_sandbox(L);
    lua_setreadonly(L, LUA_GLOBALSINDEX, false);
    if (!load(L, "=stubs", stubs) || lua_pcall(L, 0, 0, 0) != LUA_OK)
    {
        std::printf("stubs: %s\n", lua_tostring(L, -1));
        lua_close(L);
        return 1;
    }
    lua_setreadonly(L, LUA_GLOBALSINDEX, true);

    std::string label = argc == 4 ? chunk + " with " + testChunk : chunk;
    bool ran = load(L, "=" + chunk, script + test) && lua_pcall(L, 0, 0, 0) == LUA_OK;
    if (!ran)
    {
        const char* message = lua_tostring(L, -1);
        std::printf("%s\n", relocate(message ? message : chunk + ": error object is not a string", chunk, scriptLines, testChunk).c_str());
    }
    lua_close(L);

    bool ok = ran && parsed.errors.empty() && uses.found == 0;
    std::printf("luau-load -> %s: %s\n", label.c_str(), ok ? "pass" : "fail");
    return ok ? 0 : 1;
}
