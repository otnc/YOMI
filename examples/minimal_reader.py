"""The smallest useful YOMI reader: what an IME needs to import a user dictionary.

It follows SPEC.md for a Level 1 reader that does not write YOMI back. Usage: python minimal_reader.py FILE
"""

import re
import sys
import unicodedata

STANDARD_COLUMNS = ["reading", "surface", "pos", "priority", "flags", "annotation", "comment", "ext"]
FORBIDDEN = re.compile("[\0-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069]")


def unescape(text):
    return re.sub(r"\\(.)", lambda m: {"t": "\t", "n": "\n", "r": "\r"}.get(m[1], m[1]), text)


def read_yomi(data, warn=print):
    """Yields one dict per entry. Raises ValueError when the file cannot be read as YOMI."""
    lines = re.split("\r\n|\r|\n", data.decode("utf-8-sig"))
    declared = next((m[1] for m in map(re.compile(r"#\s*format:\s*(\S+)").match, lines) if m), None)
    if not declared or not declared.startswith("yomi/0."):
        raise ValueError(f"not a supported YOMI file: {declared}")
    columns, in_body = STANDARD_COLUMNS, False
    for number, line in enumerate(lines, 1):
        if not line.strip():
            continue
        if line.startswith("#"):
            header = re.match(r"#\s*columns:\s*(.*)", line)
            if header and not in_body:
                columns = header[1].split()
            continue
        in_body = True
        row = dict(zip(columns, line.split("\t")))
        reading, surface = unescape(row.get("reading", "")), unescape(row.get("surface", ""))
        if not reading.strip() or not surface or FORBIDDEN.search(line):
            warn(f"line {number}: skipped, empty or forbidden characters")
            continue
        priority = row.get("priority", "")
        yield {
            "reading": reading,
            "surface": surface,
            "pos": row.get("pos") or "unknown",
            "priority": int(priority) if re.fullmatch("-?[0-9]{1,16}", priority) else 0,
            "flags": {flag for flag in row.get("flags", "").split(",") if flag},
            "annotation": unescape(row.get("annotation", "")),
        }


def candidates(entries, reading):
    """Returns the surfaces an IME would show for a reading, best first."""
    def nfc(text):
        return unicodedata.normalize("NFC", text)

    matches = [entry for entry in entries if nfc(entry["reading"]) == nfc(reading)]
    suppressed = {entry["surface"] for entry in matches if "suppress" in entry["flags"]}
    visible = [entry for entry in matches
               if entry["surface"] not in suppressed and "suggestion-only" not in entry["flags"]]
    return [entry["surface"] for entry in sorted(visible, key=lambda entry: -entry["priority"])]


if __name__ == "__main__":
    with open(sys.argv[1], "rb") as file:
        for item in read_yomi(file.read()):
            print(item)
