import base64
import json
import pathlib
import tempfile
import unittest

import yomi

ROOT = pathlib.Path(__file__).parent.parent.parent
VECTORS = json.loads((ROOT / "testdata/conformance.json").read_text("utf-8"))


def read(vector):
    raw = base64.b64decode(vector["input_base64"]) if "input_base64" in vector else vector["input"].encode()
    source_format = vector.get("format", "yomi")
    return yomi._PARSERS[source_format](yomi.decode(raw, source_format))


class ConformanceTest(unittest.TestCase):
    def test_vectors(self):
        self.assertTrue(VECTORS)
        for vector in VECTORS:
            with self.subTest(vector["name"]):
                if vector["kind"] == "reject":
                    self.assertRaises(ValueError, read, vector)
                elif vector["kind"] == "canonical":
                    self.assertEqual(yomi.write_yomi(read(vector), sort=True), vector["expected"])
                else:
                    text = yomi.write_yomi(read(vector))
                    rows = [line for line in text.split("\n")[:-1] if not line.startswith("#")]
                    self.assertEqual(rows, vector["expected"])


class CommandTest(unittest.TestCase):
    def convert(self, raw, *options):
        with tempfile.TemporaryDirectory() as directory:
            source, target = pathlib.Path(directory, "in"), pathlib.Path(directory, "out")
            source.write_bytes(raw)
            self.assertEqual(yomi.main(["yomi.py", *options, str(source), str(target)]), 0)
            return target.read_bytes()

    def test_euc_jp_is_not_read_as_utf16(self):
        for padding in ("", "a"):
            raw = f"かんじ /漢字/\n;;{padding} -*-\n".encode("euc_jp")
            self.assertIn("かんじ\t漢字\t".encode(), self.convert(raw, "--from", "skk"))

    def test_output_has_no_carriage_return(self):
        self.assertNotIn(b"\r", self.convert("# format: yomi/0.2\nあ\t亜\n".encode()))

    def test_forbidden_characters_are_skipped_with_a_warning(self):
        result = yomi.parse_yomi("# format: yomi/0.2\nあ\t亜\u202e\nう\t鵜\u0085\nい\t胃\n")
        self.assertEqual([e.surface for e in result.entries], ["胃"])
        self.assertTrue(result.warnings)


if __name__ == "__main__":
    unittest.main()
