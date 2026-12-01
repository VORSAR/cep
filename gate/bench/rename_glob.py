"""The Python rename proof's glob name matcher (decisions.md, S1.1c-12's PR 1 review, answer 5): Go path.Match's
results, so both proofs read the shared table gate/bench/tests/testdata/renamecheck/name_patterns.json alike. '*' is
any run of characters but '/', '?' one character but '/', '[...]' a class with ranges, '[^...]' its negation ('!' is
no negation: '[!a]' is the class of '!' and 'a'), '\\' escapes the next character; a malformed pattern ('['
unclosed, a range with no end, a trailing '\\') matches no name (fnmatch differs on each of these, so it is not used).
"""


class MalformedPattern(Exception):
    """path.ErrBadPattern: the pattern is not a glob path.Match accepts."""


def pattern_match_differs(pattern: str, old_base: str, new_base: str) -> bool:
    """Whether a glob name pattern matches exactly one of two base names (patternMatchDiffers)."""
    return name_matches(pattern, old_base) != name_matches(pattern, new_base)


def name_matches(pattern: str, name: str) -> bool:
    """Whether the pattern matches the whole name under path.Match's rules; a malformed pattern matches none."""
    try:
        return _match(pattern, name)
    except MalformedPattern:
        return False


def token_matches_name(token: str, base: str) -> bool:
    """Whether a token's name pattern (after its last '/') matches a base name (matchesName)."""
    return name_matches(token.rpartition("/")[2], base)


def _match(pattern: str, name: str) -> bool:
    """path.Match: chunk by chunk, each '*' run before a chunk trying every skip that crosses no '/'."""
    while pattern:
        star, chunk, pattern = _scan_chunk(pattern)
        if star and not chunk:
            return "/" not in name
        rest = _match_chunk(chunk, name)
        if rest is not None and (not rest or pattern):
            name = rest
            continue
        skipped = _skip_matches(chunk, pattern, name) if star else None
        if skipped is not None:
            name = skipped
            continue
        while pattern:
            _, chunk, pattern = _scan_chunk(pattern)
            _match_chunk(chunk, "")
        return False
    return not name


def _skip_matches(chunk: str, pattern: str, name: str) -> str | None:
    """The name's rest after the chunk matches it past a skip of one or more characters but '/' (the last chunk must
    end the name), or None."""
    for skip in range(len(name)):
        if name[skip] == "/":
            return None
        rest = _match_chunk(chunk, name[skip + 1 :])
        if rest is not None and (pattern or not rest):
            return rest
    return None


def _scan_chunk(pattern: str) -> tuple[bool, str, str]:
    """scanChunk: the leading '*' run, then the chunk up to the next '*' outside a class, then the rest."""
    stripped = pattern.lstrip("*")
    star = len(stripped) != len(pattern)
    in_range = False
    i = 0
    while i < len(stripped):
        c = stripped[i]
        if c == "\\" and i + 1 < len(stripped):
            i += 1
        elif c == "[":
            in_range = True
        elif c == "]":
            in_range = False
        elif c == "*" and not in_range:
            break
        i += 1
    return star, stripped[:i], stripped[i:]


def _match_chunk(chunk: str, s: str) -> str | None:
    """matchChunk: the rest of s after the chunk matches its start, or None; the whole chunk is read even after a
    mismatch, so a malformed one raises MalformedPattern whatever s holds."""
    failed = False
    while chunk:
        failed = failed or not s
        head = chunk[0]
        if head == "[":
            char = "" if failed else s[0]
            s = s if failed else s[1:]
            matched, chunk = _match_class(chunk[1:], char)
            failed = failed or not matched
        elif head == "?":
            if not failed:
                failed = s[0] == "/"
                s = s[1:]
            chunk = chunk[1:]
        else:
            if head == "\\":
                chunk = chunk[1:]
                if not chunk:
                    raise MalformedPattern
            if not failed:
                failed = chunk[0] != s[0]
                s = s[1:]
            chunk = chunk[1:]
    return None if failed else s


def _match_class(chunk: str, char: str) -> tuple[bool, str]:
    """A class after its '[': whether char matches it ('^' negating) and the chunk after its ']'."""
    negated = chunk.startswith("^")
    chunk = chunk[1:] if negated else chunk
    matched = False
    ranges = 0
    while not (chunk.startswith("]") and ranges > 0):
        low, chunk = _class_char(chunk)
        high = low
        if chunk[0] == "-":
            high, chunk = _class_char(chunk[1:])
        matched = matched or (char != "" and low <= char <= high)
        ranges += 1
    return matched != negated, chunk[1:]


def _class_char(chunk: str) -> tuple[str, str]:
    """getEsc: a class's next character (a '\\' escaping it) and the chunk after it, which must not be empty."""
    if not chunk or chunk[0] in "-]":
        raise MalformedPattern
    if chunk[0] == "\\":
        chunk = chunk[1:]
        if not chunk:
            raise MalformedPattern
    if len(chunk) == 1:
        raise MalformedPattern
    return chunk[0], chunk[1:]
