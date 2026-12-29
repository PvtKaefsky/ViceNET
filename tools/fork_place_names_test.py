"""Tests fork_place_names.py on made-up rows, and that the game is asked for every label.

Usage: python3 -B tools/fork_place_names_test.py
"""

import json
import pathlib
import re
import tempfile
import unittest
from unittest import mock

import fork_place_names as tool


class JoinTest(unittest.TestCase):
    def test_choice_among_wordings(self):
        cases = {
            "the map pin's words come first": ({"PIN": "Маяк", "ROW": "Пирс", "A": "Мол", "B": "Мол"}, "Маяк"),
            "then those of places.tsv": ({"ROW": "Пирс", "A": "Мол", "B": "Мол"}, "Пирс"),
            "then the most frequent ones": ({"A": "Пирс", "B": "Мол", "C": "Мол"}, "Мол"),
            "a fuller wording replaces the pin's": ({"PIN": "«Маяк»", "A": "Кафе «Маяк»"}, "Кафе «Маяк»"),
            "a fuller wording may differ in marks and case": ({"PIN": "Кафе Маяк", "A": "«Маяк», кафе «маяк»"},
                                                             "«Маяк», кафе «маяк»"),
            "a shared wording stays": ({"PIN": "Маяк", "A": "Маяк", "B": "На Маяке"}, "Маяк"),
        }
        for rule, (read, want) in cases.items():
            with self.subTest(rule):
                self.assertEqual(tool.join({"Made Up Pier": list(read)}, read, {"PIN"}, {"ROW"}),
                                 {"Made Up Pier": want})

    def test_read_name_wins_over_built_one(self):
        with mock.patch.dict(tool.BUILT, {"Made Up Garage": "Гараж у маяка"}):
            for words, want in ((None, "Гараж у маяка"), ("", "Гараж у маяка"), ("Старый гараж", "Старый гараж")):
                with self.subTest(words):
                    self.assertEqual(tool.join({"Made Up Garage": ["A"]}, {"A": words}, set(), set()),
                                     {"Made Up Garage": want})

    def test_fixed_name_wins_and_left_out_name_gets_none(self):
        with mock.patch.dict(tool.FIXED, {"Made Up Shop": "Лавка"}), mock.patch.object(tool, "LEFT_OUT", {"Made Up"}):
            self.assertEqual(tool.join({"Made Up Shop": ["A"], "Made Up": ["A"]}, {"A": "Маяк"}, set(), set()),
                             {"Made Up Shop": "Лавка"})

    def test_logs(self):
        with tempfile.TemporaryDirectory() as folder:
            folder = pathlib.Path(folder)
            (folder / "places.tsv").write_text("name\tlabel\tsources\n", encoding="utf-8")
            (folder / "labels").write_text("stored name\tlabel\nMade Up Pier\t0000000A\nMade Up Shop\t0000000B\n",
                                           encoding="utf-8")
            (folder / "old names").write_text("old name\tstored name\nOld Pier\tMade Up Pier\nOld Shop\tMade Up Shop\n",
                                              encoding="utf-8")
            (folder / "old").write_text("[INFO] PN 0000000A Мол\n", encoding="utf-8")
            (folder / "new").write_text("[INFO] PN 0000000A Старый\u00a0пирс \n[INFO] PN done 1\n", encoding="utf-8")
            (folder / "none").write_text("[INFO] PN done 0\n", encoding="utf-8")
            with (mock.patch.object(tool, "LABELS", folder / "labels"),
                  mock.patch.object(tool, "OLD_NAMES", folder / "old names")):
                tool.main(folder, folder / "out", [folder / "old", folder / "new"])
                with self.assertRaises(SystemExit):
                    tool.main(folder, folder / "out", [folder / "none"])
            self.assertEqual(json.loads((folder / "out").read_bytes()), {"Made Up Pier": "Старый пирс", "Old Pier": "Старый пирс"})

    def test_old_names_are_apart_from_stored_ones(self):
        stored = {row["stored name"] for row in tool.rows(tool.LABELS)}
        old = {row["old name"]: row["stored name"] for row in tool.rows(tool.OLD_NAMES)}
        self.assertFalse(stored & set(old))
        self.assertLessEqual(set(old.values()), stored)

    def test_game_is_asked_for_every_label(self):
        asked = re.search('LABELS = "(.*)"', tool.LABELS.with_name("fork_place_names.luau").read_text(encoding="utf-8"))[1]
        self.assertLessEqual({row["label"] for row in tool.rows(tool.LABELS)}, set(re.findall("[0-9A-F]{8}", asked)))


if __name__ == "__main__":
    unittest.main()
