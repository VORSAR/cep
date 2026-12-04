"""VORSAR_CEP_WORKERS (design note §4): an ASCII decimal from 1 to 512, or unset for the CPU count."""

import math
import os
import re
from collections.abc import Callable, Mapping

NAME = "VORSAR_CEP_WORKERS"
MAX_WORKERS = 512
_GRAMMAR = re.compile(r"[1-9][0-9]{0,2}")


class WorkersError(Exception):
    """The setting is malformed; the run stops with exit 2."""


def parse(environ: Mapping[str, str], cpu_count: Callable[[], int | None] = os.process_cpu_count) -> int:
    text = environ.get(NAME)
    if text is None:
        return max(cpu_count() or 1, 1)
    if not _GRAMMAR.fullmatch(text) or int(text) > MAX_WORKERS:
        raise WorkersError(f"{NAME} must be a decimal from 1 to {MAX_WORKERS}, got {text!r}")
    return int(text)


def split(n: int, rows: int) -> tuple[int, int]:
    """(rows at once, CPUs per row) for a run of `n` CPUs and `rows` rows that may run beside others.

    Each row gets a fixed share, so rows running side by side do not each spread over every CPU and slow one another
    down. About the square root of `n` rows run at once, never more than there are rows, and the CPUs are divided
    evenly between them: 14 CPUs among many rows are 3 rows of 4, and a lone row keeps all 14. Each is at least 1.
    """
    at_once = max(1, min(math.isqrt(n), rows))
    return at_once, max(1, n // at_once)
