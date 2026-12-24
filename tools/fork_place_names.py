"""Joins the names read from the game with fork_place_labels.tsv into fork_places_ru.json.

Usage: fork_place_names.py <gamedata/runtime/locations> <out.json> <game log>...

A log holds the lines that fork_place_names.luau writes. Where several logs
name one label, the last one counts. Prints the names no log has words for, the
built names in use and the names whose labels gave different words. After a
game update these are read by eye. Exits 1 where the logs hold no name.

FIXED replaces the game's words. BUILT stands only while the game gives a name
no words. The names in LEFT_OUT get no Russian name.
"""

import collections
import json
import pathlib
import re
import sys

LABELS = pathlib.Path(__file__).resolve().parent / "fork_place_labels.tsv"
FIXED = {
    "Police Impound, Vice Beach": "Штрафстоянка полиции Вайс-Бич",
    "Joias & Diamantes Richardson": "Ювелирный магазин «Ричардсон»",
}
BUILT = {
    "Apartment of Bayside": "Апартаменты в Бэйсайде",
    "Casa of the Jason nas Keys": "Дом Джейсона",
    "Downtown Automotivo Mitchel": "Автоцентр Митчела",
    "Garage 7th Avenue": "Гараж на 7-й авеню",
    "Garage Atlantic Court": "Гараж на Атлантик-корт",
    "Garage Bonita Court": "Гараж на Бонита-корт",
    "Garage Caledonia Boulevard": "Гараж на бульваре Каледония",
    "Garage Del Rio Boulevard": "Гараж на бульваре Дель-Рио",
    "Garage McClane": "Гараж Макклейна",
    "Garage NE 15th Street": "Гараж на Северо-Восточной 15-й улице",
    "Garage Paradise": "Гараж «Рай»",
    "Garage Persistence Road": "Гараж на Персистенс-роуд",
    "Garage Scuttlebutt Drive": "Гараж на Скатлбатт-драйв",
    "Garage Shore Court": "Гараж на Шор-корт",
    "Garage Thompson Court": "Гараж на Томпсон-корт",
    "Garage Vela Rota Drive": "Гараж на Вела-Рота-драйв",
    "Garage of the estação of Port Gellhorn": "Гараж у станции Порт-Геллхорн",
    "Motel of Port Gellhorn": "Мотель в Порт-Геллхорне",
    "Wyatt Motors": "Wyatt Motors",
}
PEOPLE = "Antonio|Gabriella|Grayson|Maven"
OTHER_PLACE = ("Alpha|Autograph|Big House|Empowered|Farmacia|Fleeca|Goliath|Health|Jiā|Kimberley|Manatees|Mezzasega|"
               "Mini Mart|Roval|Sumerian")
PLAIN_WORD = ("Brawls|Center|Central|Evoke|Heat|Heath|International|MID|Marbles|Palazzo|Paperclips|Plush|Slinger|"
              "Suburban|Swallow")
LEFT_OUT = set("|".join((PEOPLE, OTHER_PLACE, PLAIN_WORD)).split("|"))


def rows(path):
    """Returns the rows of a tab-separated file as dicts keyed by its first line."""
    head, *rest = [line.split("\t") for line in path.read_text(encoding="utf-8").split("\n") if line]
    return [dict(zip(head, row)) for row in rest]


def plain(words):
    """Returns words in lower case without quotation marks."""
    return re.sub("[«»]", "", words).lower()


def pick(answers, pins, placed):
    """Returns the wording a name gets from answers, its (label, words) pairs.

    The words of a label in pins come first, then those of one in placed, then
    the most frequent ones. A longer wording that holds the chosen one replaces
    it, unless several labels share the chosen one.
    """
    forms = collections.Counter(words for _, words in answers)
    known = ([words for label, words in answers if label in pins]
             or [words for label, words in answers if label in placed]
             or [words for _, words in answers])
    base = collections.Counter(known).most_common(1)[0][0]
    fuller = [words for words in forms if plain(base) in plain(words) and len(plain(words)) > len(plain(base))]
    return max(fuller, key=len) if fuller and forms[base] == 1 else base


def join(labels, read, pins, placed):
    """Returns the Russian name of each stored name in labels, which maps it to its labels.

    read maps a label to the game's words. pins and placed are the labels of
    the map's pins and of places.tsv.
    """
    names = {}
    for name, its_labels in labels.items():
        answers = [(label, read[label]) for label in its_labels if read.get(label)]
        if not answers and name in BUILT:
            names[name] = BUILT[name]
            print("built:", name, "=", names[name])
        elif not answers:
            print("no answer:", name)
        elif name not in LEFT_OUT:
            names[name] = FIXED.get(name) or pick(answers, pins, placed)
            forms = sorted({words for _, words in answers})
            if len(forms) > 1:
                print("chosen:", name, "=", names[name], "of", forms)
    return names


def main(locations, out, logs):
    """Reads the logs and the tables, and writes the joined names to out."""
    read = {}
    for log in logs:
        for label, words in re.findall(r"PN ([0-9A-F]{8}) (.*)", pathlib.Path(log).read_text(encoding="utf-8")):
            read[label] = words.replace("\u00a0", " ").strip()
    if not read:
        sys.exit("no names in the logs")
    locations = pathlib.Path(locations)
    pins = {row["label"] for path in locations.glob("*.tsv") if path.name != "areas.tsv"
            for row in rows(path) if "poi" in row.get("sources", "").split(";")}
    placed = {row["label"] for row in rows(locations / "places.tsv")}
    labels = collections.defaultdict(list)
    for row in rows(LABELS):
        labels[row["stored name"]].append(row["label"])
    names = join(labels, read, pins, placed)
    text = json.dumps(dict(sorted(names.items())), ensure_ascii=False, indent=1)
    pathlib.Path(out).write_bytes((text + "\n").encode())
    print(len(names), "names,", sum(bool(re.search("[а-яё]", words, re.I)) for words in names.values()), "in Cyrillic")


if __name__ == "__main__":
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    sys.stdout.reconfigure(encoding="utf-8")
    main(sys.argv[1], sys.argv[2], sys.argv[3:])
