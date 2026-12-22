"""Check the aggregation used by the API retrieval benchmark."""

import unittest

from fixture import Query
from run import summarize


class MetricTests(unittest.TestCase):
    def test_recall_counts_the_fraction_of_distinct_relevant_tools(self):
        deck = [
            Query(0, "core", "media", "create an image", ("one", "two", "three")),
            Query(1, "hold", "media", "compose a song", ("four", "five")),
            Query(2, "hold", "negative", "order pizza", ()),
            Query(3, "core", "negative", "track a parcel", ()),
            Query(4, "dev", "media", "make a film", ("six",)),
        ]
        collected = {
            "BuildMS": 19,
            "Samples": [
                {"Query": 0, "IDs": ["wrong", "one", "one", "two", "noise"], "MS": 1},
                {"Query": 1, "IDs": ["five"], "MS": 2},
                {"Query": 2, "IDs": ["one"], "MS": 4},
                {"Query": 3, "IDs": [], "MS": 6},
                {"Query": 4, "IDs": ["six"], "MS": 700},
            ],
        }

        stats = summarize(deck, collected)

        self.assertEqual(stats["positives"], 2)
        self.assertEqual(stats["negatives"], 2)
        self.assertEqual(stats["hit1"], .5)
        self.assertAlmostEqual(stats["recall5"], (2 / 3 + 1 / 2) / 2)
        self.assertEqual(stats["negative_return_rate"], .5)
        self.assertEqual(stats["p95_ms"], 6)
        self.assertEqual(stats["build_ms"], 19)


if __name__ == "__main__":
    unittest.main()
