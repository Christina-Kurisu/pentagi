import unittest

from cases import DATA
from contracts import REGISTRY, VALIDATORS
from referencing.exceptions import NoSuchResource


class ContractsTest(unittest.TestCase):
    def test_validator_closed_context_records(self):
        for vector in DATA["schema_cases"]:
            with self.subTest(vector["id"]):
                self.assertEqual(VALIDATORS[vector["definition"]].is_valid(vector["value"]), vector["valid"])

    def test_registry_denies_unapproved_resolution(self):
        with self.assertRaises(NoSuchResource):
            REGISTRY.get_or_retrieve("https://urca.invalid/unapproved.schema")
