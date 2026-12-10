"""VORSAR_CEP_WORKERS, and the run's CPUs split between the rows that run at once."""

import unittest

from gate.runner import workers


class Parse(unittest.TestCase):
    def test_a_count_from_1_to_512_is_accepted(self):
        for text, want in (("1", 1), ("7", 7), ("512", 512)):
            with self.subTest(text):
                self.assertEqual(workers.parse({"VORSAR_CEP_WORKERS": text}, lambda: 99), want)

    def test_any_other_text_is_refused_naming_the_variable(self):
        for text in ("0", "513", "999", "1000", " 4", "4 ", "+4", "-1", "04", "4_0", "٤", "", "abc", "4\n", "0x4"):
            with self.subTest(text):
                with self.assertRaises(workers.WorkersError) as caught:
                    workers.parse({"VORSAR_CEP_WORKERS": text}, lambda: 99)
                self.assertIn("VORSAR_CEP_WORKERS", str(caught.exception))

    def test_unset_is_the_process_cpu_count(self):
        self.assertEqual(workers.parse({}, lambda: 6), 6)

    def test_an_unknown_cpu_count_is_one(self):
        self.assertEqual(workers.parse({}, lambda: None), 1)


class Split(unittest.TestCase):
    """The run's CPUs divided between the rows that run at once: (rows at once, CPUs per row)."""

    def test_fourteen_cpus_among_many_rows_are_three_rows_of_four(self):
        self.assertEqual(workers.split(14, 36), (3, 4))

    def test_a_run_of_one_row_gives_it_every_cpu(self):
        self.assertEqual(workers.split(14, 1), (1, 14))

    def test_fewer_rows_than_the_square_root_share_every_cpu(self):
        self.assertEqual(workers.split(14, 2), (2, 7))

    def test_the_listed_splits(self):
        # By hand: rows at once = max(1, min(isqrt(n), rows)), each row's share = max(1, n // rows at once).
        table = (
            ((14, 36), (3, 4)),
            ((14, 1), (1, 14)),
            ((14, 2), (2, 7)),
            ((4, 18), (2, 2)),
            ((4, 1), (1, 4)),
            ((1, 5), (1, 1)),
            ((16, 40), (4, 4)),
            ((512, 100), (22, 23)),
            ((2, 3), (1, 2)),
            ((8, 3), (2, 4)),
            ((5, 0), (1, 5)),
        )
        for (n, rows), want in table:
            with self.subTest(n=n, rows=rows):
                self.assertEqual(workers.split(n, rows), want)

    def test_every_split_uses_at_most_the_cpus_and_at_least_one_each(self):
        checked = 0
        for n in range(1, workers.MAX_WORKERS + 1):
            for rows in range(61):
                at_once, share = workers.split(n, rows)
                if not (at_once >= 1 and share >= 1 and at_once * share <= n and at_once <= max(rows, 1)):
                    self.fail(f"split({n}, {rows}) = ({at_once}, {share})")
                checked += 1
        self.assertEqual(checked, 512 * 61)  # the witness: every pair was checked


if __name__ == "__main__":
    unittest.main()
