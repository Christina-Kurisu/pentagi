import base64
import json
import os
from pathlib import Path
import unittest

from jsonschema import Draft202012Validator
import wire

CONTRACT = Path(os.environ["URCA_U11_CONTRACT_DIR"]) if "URCA_U11_CONTRACT_DIR" in os.environ else Path(__file__).resolve().parents[3] / "urca/contracts/v0"


def validator(schema, definition):
    if definition == "__root__":
        return Draft202012Validator(schema)
    return Draft202012Validator({"$schema": schema["$schema"], "$defs": schema["$defs"], "$ref": "#/$defs/" + definition})


class WireTest(unittest.TestCase):
    def test_load_vocabulary_vectors(self):
        schema = json.loads((CONTRACT / "common.schema.json").read_text())
        Draft202012Validator.check_schema(schema)
        cases = json.loads((CONTRACT / "fixtures/vocabulary-vectors.json").read_text())["cases"]
        for c in cases:
            with self.subTest(c["id"]):
                raw = base64.b64decode(c["raw_base64"], validate=True)
                if c["stage"] == "wire":
                    with self.assertRaisesRegex(wire.WireError, "^" + c["code"] + "$"):
                        wire.load(raw)
                    continue
                value = wire.load(raw)
                self.assertEqual(validator(schema, c["definition"]).is_valid(value), c["stage"] == "accepted")
                if "expected_value" in c:
                    self.assertEqual(value, c["expected_value"])

    def test_load_bounds_and_unicode_distinctions(self):
        self.assertEqual(wire.load(b"0" + b" " * 16383), 0)
        with self.assertRaisesRegex(wire.WireError, "^body_budget$"):
            wire.load(b"0" + b" " * 16384)
        self.assertEqual(wire.load(b"[" * 32 + b"0" + b"]" * 32), [[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[0]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]])
        with self.assertRaisesRegex(wire.WireError, "^depth_budget$"):
            wire.load(b"[" * 33 + b"0" + b"]" * 33)
        self.assertEqual(len(wire.load(b"[" + b"0," * 4094 + b"0]")), 4095)
        with self.assertRaisesRegex(wire.WireError, "^node_budget$"):
            wire.load(b"[" + b"0," * 4095 + b"0]")
        self.assertNotEqual(wire.load('"é"'.encode()), wire.load('"e\\u0301"'.encode()))

    def test_load_decimal_range_sweep(self):
        schema = json.loads((CONTRACT / "common.schema.json").read_text())
        unsigned, signed = validator(schema, "DecimalU64"), validator(schema, "DecimalI64")
        samples = {0, -1, 1, 18446744073709551615, 18446744073709551616, -9223372036854775808, -9223372036854775809, 9223372036854775807, 9223372036854775808}
        for exponent in range(67):
            for offset in (-1, 0, 1):
                samples.update((2 ** exponent + offset, -(2 ** exponent) + offset))
        for bound in ("18446744073709551615", "9223372036854775807", "9223372036854775808"):
            for i in range(len(bound)):
                for digit in "0123456789":
                    samples.add(int(bound[:i] + digit + bound[i+1:]))
        for value in sorted(samples):
            raw = json.dumps(str(value)).encode()
            text = wire.load(raw)
            self.assertEqual(unsigned.is_valid(text), 0 <= value <= 18446744073709551615, str(value))
            self.assertEqual(signed.is_valid(text), -9223372036854775808 <= value <= 9223372036854775807, str(value))


if __name__ == "__main__":
    unittest.main()
