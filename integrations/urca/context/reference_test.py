import copy
import unittest

from cases import DATA, scene
from reference import evaluate


class ReferenceTest(unittest.TestCase):
    def test_evaluate_context_eligibility(self):
        for vector in DATA["semantic_cases"]:
            with self.subTest(vector["id"]):
                value = scene(vector)
                original = copy.deepcopy(value)
                result = evaluate(value)
                self.assertEqual(value, original)
                self.assertEqual({k: result[k] for k in ("eligible", "code")}, vector["expected"])
                if vector.get("expected_lookups") is not None:
                    self.assertEqual(result["lookups"], vector["expected_lookups"])
                if result["code"] in ("access_denied", "request_shape_invalid", "duplicate_key", "utf8", "unsupported_mode"):
                    self.assertEqual(result["lookups"], [])
