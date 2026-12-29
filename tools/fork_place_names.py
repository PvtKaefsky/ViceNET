"""Joins the names read from the game with fork_place_labels.tsv into fork_places_ru.json.

Usage: fork_place_names.py <gamedata/runtime/locations> <out.json> <game log>...

A log holds the lines that fork_place_names.luau writes. Where several logs
name one label, the last one counts. Prints the names no log has words for, the
built names in use and the names whose labels gave different words. After a
game update these are read by eye. Exits 1 where the logs hold no name.

FIXED replaces the game's words. BUILT stands only while the game gives a name
no words. The names in LEFT_OUT get no Russian name. Each old name in
fork_place_old_names.tsv, which texts in earlier saves can hold, gets the
Russian name of the stored name that replaced it.
"""

import collections
import json
import pathlib
import re
import sys

LABELS = pathlib.Path(__file__).resolve().parent / "fork_place_labels.tsv"
OLD_NAMES = LABELS.with_name("fork_place_old_names.tsv")
FIXED = {
    "Vice Beach Police Impound": "Штрафстоянка полиции Вайс-Бич",
    "Richardson Jewelry & Diamonds": "Ювелирный магазин «Ричардсон»",
}
BUILT = {
    "7th Avenue Garage": "Гараж на 7-й авеню",
    "Atlantic Court Garage": "Гараж на Атлантик-корт",
    "Bayside Apartment": "Апартаменты в Бэйсайде",
    "Bonita Court Garage": "Гараж на Бонита-корт",
    "Caledonia Boulevard Garage": "Гараж на бульваре Каледония",
    "Del Rio Boulevard Garage": "Гараж на бульваре Дель-Рио",
    "Jason's Keys House": "Дом Джейсона",
    "McClane Garage": "Гараж Макклейна",
    "Mitchel Auto Center": "Автоцентр Митчела",
    "NE 15th Street Garage": "Гараж на Северо-Восточной 15-й улице",
    "Paradise Garage": "Гараж «Рай»",
    "Persistence Road Garage": "Гараж на Персистенс-роуд",
    "Port Gellhorn Motel": "Мотель в Порт-Геллхорне",
    "Port Gellhorn Station Garage": "Гараж у станции Порт-Геллхорн",
    "Scuttlebutt Drive Garage": "Гараж на Скатлбатт-драйв",
    "Shore Court Garage": "Гараж на Шор-корт",
    "Thompson Court Garage": "Гараж на Томпсон-корт",
    "Vela Rota Drive Garage": "Гараж на Вела-Рота-драйв",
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
    names |= {row["old name"]: names[row["stored name"]] for row in rows(OLD_NAMES) if row["stored name"] in names}
    text = json.dumps(dict(sorted(names.items())), ensure_ascii=False, indent=1)
    pathlib.Path(out).write_bytes((text + "\n").encode())
    print(len(names), "names,", sum(bool(re.search("[а-яё]", words, re.I)) for words in names.values()), "in Cyrillic")


if __name__ == "__main__":
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    sys.stdout.reconfigure(encoding="utf-8")
    main(sys.argv[1], sys.argv[2], sys.argv[3:])
