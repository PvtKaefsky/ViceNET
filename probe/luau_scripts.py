"""Writes the Luau scripts plugin/src/vicenet.cpp writes at game start.

Usage: luau_scripts.py <vicenet.cpp> <output directory>

For each of vicenet_ui.luau and vicenet_apps.luau, the text is the sequence of
appendS and appendU calls on src that follow the script's path line, up to the
end of its R"LUA( literal. String literals, VN_VERSION and the raw literal are
copied; each appendU value is a stand-in integer and each appendS of a variable
a stand-in digit string, as the run-time values are addresses, offsets, sizes
and session ids. Exits 1 naming the script and the call where a call on src
takes another form.
"""

import re
import sys

SCRIPTS = ("vicenet_ui.luau", "vicenet_apps.luau")
CALL = "(src, sizeof(src), "
LITERAL = re.compile(r'"((?:[^"\\\n]|\\.)*)"|(VN_VERSION)|(\s+)')
ESCAPES = {"n": "\n", "t": "\t", '"': '"', "\\": "\\"}


def unescape(text):
    """Returns a C string literal's body with its escapes replaced."""
    if any(c not in ESCAPES for c in re.findall(r"\\(.)", text)):
        return None
    return re.sub(r"\\(.)", lambda m: ESCAPES[m.group(1)], text)


def literals(arg, version):
    """Returns the concatenation of C string literals and VN_VERSION in arg, or None."""
    out, at = [], 0
    while at < len(arg):
        m = LITERAL.match(arg, at)
        if m is None:
            return None
        if m.group(1) is not None:
            text = unescape(m.group(1))
            if text is None:
                return None
            out.append(text)
        elif m.group(2):
            out.append(version)
        at = m.end()
    return "".join(out)


def script(source, name, version):
    """Returns the text the plugin writes for the script name."""
    start = source.index('"%s");' % name)
    raw_open = source.index('appendS%sR"LUA(' % CALL, start)
    raw_close = source.index(')LUA");', raw_open)
    out, stand_in, at = [], 0, start
    while True:
        at = source.find(CALL, at)
        if at < 0 or at > raw_open:
            break
        head = re.search(r"\w*$", source[:at]).group(0)
        end = source.index(");", at)
        arg = source[at + len(CALL):end]
        text = literals(arg, version)
        if head == "appendU":
            stand_in += 1
            out.append(str(4096 * stand_in))
        elif head == "appendS" and re.fullmatch(r"[A-Za-z_]\w*", arg) and arg != "VN_VERSION":
            out.append("1234567890")
        elif head == "appendS" and text is not None:
            out.append(text)
        else:
            sys.exit("luau-load -> %s: cannot read the call %s%s%s);" % (name, head, CALL, arg))
        at = end
    out.append(source[raw_open + len('appendS%sR"LUA(' % CALL):raw_close])
    return "".join(out)


def main():
    with open(sys.argv[1], encoding="latin-1", newline="") as f:
        source = f.read()
    version = re.search(r'#define VN_VERSION "([^"]*)"', source).group(1)
    for name in SCRIPTS:
        with open("%s/%s" % (sys.argv[2], name), "w", encoding="latin-1", newline="") as f:
            f.write(script(source, name, version))


if __name__ == "__main__":
    main()
