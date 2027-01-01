"""yomi implementation in Python (standard library only).

Reads and writes YOMI files, and converts from Mozc/Microsoft IME user dictionary TSV and SKK-JISYO. Unknown metadata, columns and ext keys are preserved. See ../../SPEC.md.
"""

from __future__ import annotations

import codecs
import json
import math
import re
import sys
import unicodedata
from dataclasses import dataclass, field
from decimal import Decimal

COLUMNS = ["reading", "surface", "pos", "priority", "flags",
           "annotation", "comment", "ext"]
METADATA_ORDER = ["format", "name", "description", "version", "language",
                  "license", "attribution", "source-format", "source",
                  "updated", "priority"]
MAX_SAFE_INTEGER = 2**53 - 1
MAX_EXT_DEPTH = 64
FORBIDDEN = re.compile("[\0-\x08\x0b\x0c\x0e-\x1f\x7f\u202a-\u202e\u2066-\u2069]")


@dataclass
class Entry:
    reading: str
    surface: str
    pos: str = "unknown"
    priority: int = 0
    flags: list = field(default_factory=list)
    annotation: str = ""
    comment: str = ""
    ext: dict = field(default_factory=dict)
    extra: dict = field(default_factory=dict)


@dataclass
class Dictionary:
    entries: list = field(default_factory=list)
    metadata: dict = field(default_factory=dict)
    extra_columns: list = field(default_factory=list)
    warnings: list = field(default_factory=list)


def _lines(text: str) -> list:
    # str.splitlines also splits on U+2028 and U+0085, which fields may contain.
    return text.replace("\r\n", "\n").replace("\r", "\n").split("\n")


def _unescape(text: str) -> str:
    return re.sub(r"\\(.)", lambda m: {
        "t": "\t", "n": "\n", "r": "\r",
    }.get(m.group(1), m.group(1)), text)


def _escape(text: str) -> str:
    return (text.replace("\\", "\\\\").replace("\t", "\\t")
            .replace("\r", "\\r").replace("\n", "\\n"))


def _unique_members(pairs: list) -> dict:
    members = dict(pairs)
    if len(members) != len(pairs):
        raise ValueError("duplicate key")
    return members


def _exact_number(literal: str) -> float:
    number = float(literal)
    if not math.isfinite(number) or (number.is_integer() and abs(number) > MAX_SAFE_INTEGER):
        raise ValueError(f"number {literal} is outside the range that can be kept exactly")
    return number


def _reject_constant(name: str):
    raise ValueError(f"{name} is not JSON")


def _check_ext_value(value, depth: int = 1) -> None:
    if isinstance(value, (dict, list)):
        if depth > MAX_EXT_DEPTH:
            raise ValueError(f"nesting is deeper than {MAX_EXT_DEPTH}")
        children = [*value, *value.values()] if isinstance(value, dict) else value
        for child in children:
            _check_ext_value(child, depth + 1)
    elif isinstance(value, str) and re.search("[\ud800-\udfff]", value):
        raise ValueError("lone surrogate")


def _parse_ext(raw: str) -> dict:
    """Raises ValueError for JSON whose meaning would change when decoded."""
    try:
        ext = json.loads(raw, object_pairs_hook=_unique_members, parse_int=_exact_number,
                         parse_float=_exact_number, parse_constant=_reject_constant)
    except RecursionError as error:
        raise ValueError("nesting is too deep") from error
    if not isinstance(ext, dict):
        raise ValueError("ext must be a JSON object")
    _check_ext_value(ext)
    return ext


def _canonical_number(number: float) -> str:
    """Formats like ECMAScript Number.prototype.toString, as RFC 8785 requires."""
    if number == 0:
        return "0"
    shortest = Decimal(repr(float(number)))
    if 1e-6 <= abs(number) < 1e21:
        text = format(shortest, "f")
        return text.rstrip("0").rstrip(".") if "." in text else text
    sign, digits, _ = shortest.normalize().as_tuple()
    mantissa = str(digits[0]) + ("." + "".join(map(str, digits[1:])) if digits[1:] else "")
    return f"{'-' if sign else ''}{mantissa}e{shortest.adjusted():+d}"


def _canonical_json(value) -> str:
    if isinstance(value, dict):
        keys = sorted(value, key=lambda key: key.encode("utf-16-be"))
        return "{" + ",".join(f"{_canonical_json(k)}:{_canonical_json(value[k])}" for k in keys) + "}"
    if isinstance(value, list):
        return "[" + ",".join(map(_canonical_json, value)) + "]"
    if isinstance(value, (int, float)) and not isinstance(value, bool):
        return _canonical_number(value)
    return json.dumps(value, ensure_ascii=False)


def _check_format(result: Dictionary) -> None:
    declared = result.metadata.get("format")
    if not declared:
        result.warnings.append("format declaration is missing; read as yomi/0.1")
        return
    version = re.fullmatch(r"yomi/([0-9]+)\.([0-9]+)", declared)
    if not version:
        raise ValueError(f"unrecognized format declaration {declared!r}")
    if version[1] != "0":
        raise ValueError(f"unsupported YOMI major version {version[1]}")
    if int(version[2]) > 1:
        result.warnings.append(f"{declared} is newer than yomi/0.1; unknown elements are preserved")


def _parse_header_line(result: Dictionary, line: str, number: int, columns: list) -> list:
    match = re.match(r"#\s*([^:]+):\s*(.*)$", line)
    if not match:
        result.warnings.append(f"line {number}: free comment line is not preserved")
        return columns
    key, value = match[1].strip(), match[2].strip()
    if key != "columns":
        if key in result.metadata:
            result.warnings.append(f"line {number}: duplicate metadata {key!r}, later value wins")
        result.metadata[key] = value
        return columns
    declared = value.split()
    if len(set(declared)) != len(declared) or not {"reading", "surface"} <= set(declared):
        result.warnings.append(f"line {number}: columns are repeated, or reading or surface is missing")
    result.extra_columns = [c for c in dict.fromkeys(declared) if c not in COLUMNS]
    return declared


def _parse_row(result: Dictionary, line: str, number: int, columns: list) -> Entry:
    row, extra = {}, {}
    for index, cell in enumerate(line.split("\t")):
        if index >= len(columns):
            name = f"x-extra-{index - len(columns) + 1}"
            if name not in result.extra_columns:
                result.extra_columns.append(name)
            result.warnings.append(f"line {number}: a field beyond the declared columns was kept in {name}")
            extra[name] = _unescape(cell)
        elif columns.index(columns[index]) != index:
            if cell:
                result.warnings.append(f"line {number}: value in the repeated column {columns[index]!r} is ignored")
        elif columns[index] in COLUMNS:
            row[columns[index]] = cell
        else:
            extra[columns[index]] = _unescape(cell)
    ext = {}
    if row.get("ext"):
        try:
            ext = _parse_ext(row["ext"])
        except ValueError as error:
            result.warnings.append(f"line {number}: {error}, ext kept as raw text")
            ext = {"x-raw-ext": row["ext"]}
    priority = 0
    if raw := row.get("priority"):
        if re.fullmatch(r"-?[0-9]{1,16}", raw) and abs(int(raw)) <= MAX_SAFE_INTEGER:
            priority = int(raw)
        else:
            result.warnings.append(f"line {number}: priority must be an integer, got {raw!r}, treated as 0")
    reading = _unescape(row.get("reading", ""))
    if not unicodedata.is_normalized("NFC", reading):
        result.warnings.append(f"line {number}: reading is not NFC; kept as is")
    return Entry(
        reading=reading,
        surface=_unescape(row.get("surface", "")),
        pos=row.get("pos") or "unknown",
        priority=priority,
        flags=[f for f in row.get("flags", "").split(",") if f],
        annotation=_unescape(row.get("annotation", "")),
        comment=_unescape(row.get("comment", "")),
        ext=ext,
        extra=extra,
    )


def _reject_unwritable(result: Dictionary) -> None:
    def is_writable(entry: Entry) -> bool:
        texts = [entry.reading, entry.surface, entry.pos, *entry.flags, entry.annotation,
                 entry.comment, *entry.extra.values(), json.dumps(entry.ext, ensure_ascii=False)]
        return bool(entry.reading.strip() and entry.surface) and not any(map(FORBIDDEN.search, texts))

    kept = [entry for entry in result.entries if is_writable(entry)]
    if len(kept) != len(result.entries):
        result.warnings.append(f"{len(result.entries) - len(kept)} entries with an empty reading or surface, "
                               "or with forbidden characters, were skipped")
        result.entries = kept


def parse_yomi(text: str) -> Dictionary:
    """Parses a YOMI file.

    Raises ValueError when the format line is unreadable or names an unsupported major version.

    >>> parse_yomi("# format: yomi/0.1\\nあ\\t亜\\n").entries[0].surface
    '亜'
    """
    result = Dictionary()
    columns = list(COLUMNS)
    for number, line in enumerate(_lines(text), 1):
        if not line.strip():
            continue
        if not line.startswith("#"):
            result.entries.append(_parse_row(result, line, number, columns))
        elif result.entries:
            result.warnings.append(f"line {number}: metadata or comment after entries is ignored")
        else:
            columns = _parse_header_line(result, line, number, columns)
    _check_format(result)
    _reject_unwritable(result)
    return result


def _serialize(entry: Entry, columns: list) -> str:
    row = {
        "reading": re.sub(r"^#", r"\\#", _escape(entry.reading)),
        "surface": _escape(entry.surface),
        "pos": entry.pos,
        "priority": str(entry.priority),
        "flags": ",".join(sorted(set(entry.flags))),
        "annotation": _escape(entry.annotation),
        "comment": _escape(entry.comment),
        "ext": _canonical_json(entry.ext) if entry.ext else "",
    }
    cells = [row[c] if c in row else _escape(entry.extra.get(c, "")) for c in columns]
    while len(cells) > 4 and cells[-1] == "":
        cells.pop()
    return "\t".join(cells)


def write_yomi(dictionary: Dictionary, sort: bool = False) -> str:
    """Returns the YOMI text. With sort=True it is the canonical form."""
    columns = COLUMNS + dictionary.extra_columns
    rows = [(entry, _serialize(entry, columns)) for entry in dictionary.entries]
    if sort:
        rows.sort(key=lambda row: (row[0].reading, -row[0].priority, row[0].surface, row[1]))
    metadata = {"format": "yomi/0.1", "language": "ja", **dictionary.metadata}
    if not str(metadata["format"]).startswith("yomi/0."):
        metadata["format"] = "yomi/0.1"
    lines = []
    for key in METADATA_ORDER + sorted(k for k in metadata if k not in METADATA_ORDER):
        if metadata.get(key):
            value = re.sub(r"[\r\n]+", " ", str(metadata[key])).strip()
            lines.append(f"# {key}: {value}")
    lines.append("# columns: " + " ".join(columns))
    return "\n".join(lines + [line for _, line in rows]) + "\n"


_POS_MAP = {
    "名詞": "noun", "一般名詞": "noun", "人名": "proper-noun.person",
    "姓": "proper-noun.person.family", "地名": "proper-noun.place",
    "顔文字": "symbol.emoticon", "その他": "unknown",
    "短縮よみ": "unknown", "短縮読み": "unknown",
    "抑制単語": "unknown", "サジェストのみ": "unknown",
}
_POS_FLAGS = {
    "短縮よみ": ["abbreviation", "standalone-only"],
    "短縮読み": ["abbreviation", "standalone-only"],
    "抑制単語": ["suppress"], "サジェストのみ": ["suggestion-only"],
}


def parse_tsv_user(text: str) -> Dictionary:
    """Mozc / Google Japanese Input / Microsoft IME user dictionary."""
    result = Dictionary()
    for number, line in enumerate(_lines(text), 1):
        if not line.strip():
            continue
        cells = line.split("\t")
        if line.startswith("#") or len(cells) < 2:
            result.warnings.append(f"line {number}: skipped, a comment or fewer than 2 columns")
            continue
        entry = Entry(reading=cells[0], surface=cells[1], annotation="\t".join(cells[3:]))
        if name := cells[2] if len(cells) > 2 else "":
            entry.pos = _POS_MAP.get(name, "unknown")
            entry.flags = list(_POS_FLAGS.get(name, []))
            entry.ext["x-original-pos"] = {"format": "tsv-user", "name": name, "pos": entry.pos}
            if name not in _POS_MAP:
                result.warnings.append(f"line {number}: part of speech {name!r} is not mapped, kept in ext")
        result.entries.append(entry)
    _reject_unwritable(result)
    return result


_LISP_STRING = r'"(?:\\.|[^"\\])*"'
_LISP_ESCAPE = re.compile(r"\\(?:([0-7]{1,3})|x\{([0-9a-fA-F]{1,6})\}|x([0-9a-fA-F]{1,6})|(.))")


def _evaluate_concat(expression: str):
    """Returns the text of a (concat "literal"...) candidate, or None."""
    if not re.fullmatch(rf"\(concat\s+(?:{_LISP_STRING}\s*)+\)", expression):
        return None

    def decode(match) -> str:
        octal, braced, digits, char = match.groups()
        if char:
            return {"n": "\n", "t": "\t", "r": "\r"}.get(char, char)
        code = int(octal, 8) if octal else int(braced or digits, 16)
        # Octal escapes above \177 are raw bytes in Emacs, not characters.
        if code > (0x7f if octal else 0x10ffff) or 0xd800 <= code <= 0xdfff:
            raise ValueError("escape is not a character")
        return chr(code)

    try:
        return "".join(_LISP_ESCAPE.sub(decode, s[1:-1]) for s in re.findall(_LISP_STRING, expression))
    except ValueError:
        return None


def _split_outside_lisp(text: str, separator: str, maxsplit: int = -1) -> list:
    """Splits on separators that are outside quotes and parentheses."""
    parts, start, depth, quoted, index = [], 0, 0, False, 0
    while index < len(text):
        char = text[index]
        if quoted and char == "\\":
            index += 1
        elif char == '"':
            quoted = not quoted
        elif not quoted and char in "()":
            depth += 1 if char == "(" else -1
        elif not quoted and depth == 0 and char == separator and len(parts) != maxsplit:
            parts.append(text[start:index])
            start = index + 1
        index += 1
    return parts + [text[start:]]


def parse_skk(text: str) -> Dictionary:
    """SKK-JISYO dictionary."""
    result = Dictionary()
    okuri_section = False
    for number, line in enumerate(_lines(text), 1):
        if not line.strip():
            continue
        if line.startswith(";"):
            if "okuri-ari" in line or "okuri-nasi" in line:
                okuri_section = "okuri-ari" in line
            elif "-*-" not in line:
                result.warnings.append(f"line {number}: comment is not carried over: {line}")
            continue
        match = re.match(r"(\S+)[ \t]+/(.*)/\s*$", line)
        if not match:
            result.warnings.append(f"line {number}: skipped, not an SKK dictionary line")
            continue
        reading, flags, skk = match[1], [], {}
        okuri = re.fullmatch(r"(.*[^\x00-\x7f])([a-z])", reading)
        if okuri_section and okuri:
            reading, flags, skk = okuri[1], ["okurigana-stem"], {"okuri": okuri[2]}
        if reading.startswith(">") or reading.endswith(">"):
            skk["affix_marker"] = "suffix" if reading.startswith(">") else "prefix"
        candidates = [c for c in _split_outside_lisp(match[2], "/") if c]
        for rank, candidate in enumerate(candidates):
            surface, *annotation = _split_outside_lisp(candidate, ";", 1)
            own_skk = dict(skk)
            literal = _evaluate_concat(surface)
            if literal is not None:
                own_skk["expression"] = surface
                surface = literal
            elif re.match(r"\([a-zA-Z][\w-]*(\s|\))", surface, re.ASCII):
                result.warnings.append(
                    f"line {number}: dynamic SKK candidate not carried over: {surface}")
                continue
            result.entries.append(Entry(
                reading=reading, surface=surface, priority=-rank, flags=list(flags),
                annotation="".join(annotation), ext={"x-skk": own_skk} if own_skk else {},
            ))
    _reject_unwritable(result)
    return result


# Python maps these EUC-JP characters by JIS X 0208. SPEC.md requires the WHATWG table.
_EUC_JP_TO_WHATWG = str.maketrans("〜‖−£¬¢", "～∥－￡￢￠")


def decode(raw: bytes, source_format: str) -> str:
    """Decodes dictionary bytes. Raises UnicodeDecodeError instead of replacing bytes."""
    if source_format == "yomi":
        return raw.decode("utf-8-sig")
    if raw.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)):
        return raw.decode("utf-16")
    for encoding in ("utf-8-sig", "euc_jp", "cp932"):
        try:
            text = raw.decode(encoding)
        except UnicodeDecodeError:
            continue
        return text.translate(_EUC_JP_TO_WHATWG) if encoding == "euc_jp" else text
    return raw.decode("utf-8-sig")


_PARSERS = {"yomi": parse_yomi, "tsv-user": parse_tsv_user, "skk": parse_skk}


def main(argv: list) -> int:
    args = argv[1:]
    source_format = "yomi"
    if len(args) > 1 and args[0] == "--from":
        source_format, args = args[1], args[2:]
    if not 1 <= len(args) <= 2 or source_format not in _PARSERS:
        print("usage: yomi.py [--from yomi|tsv-user|skk] INPUT [OUTPUT]", file=sys.stderr)
        return 2
    try:
        with open(args[0], "rb") as handle:
            dictionary = _PARSERS[source_format](decode(handle.read(), source_format))
    except (OSError, ValueError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 1
    for warning in dictionary.warnings:
        print(f"warning: {warning}", file=sys.stderr)
    # Bytes, because text mode would write CRLF on Windows.
    output = write_yomi(dictionary).encode("utf-8")
    if len(args) > 1:
        with open(args[1], "wb") as handle:
            handle.write(output)
    else:
        sys.stdout.buffer.write(output)
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
