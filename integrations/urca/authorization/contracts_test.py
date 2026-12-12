import unittest

from cases import DATA
from contracts import REGISTRY, valid
from referencing.exceptions import NoSuchResource


class ContractsTest(unittest.TestCase):
    def test_contracts_validate_closed_shapes(self):
        for case in DATA['schema_cases']:
            with self.subTest(case['id']):
                self.assertEqual(valid(case['component'], case['definition'], case['value']), case['valid'])

    def test_registry_refuses_unknown_schema(self):
        with self.assertRaises(NoSuchResource):
            REGISTRY.get_or_retrieve('https://urca.invalid/unapproved.schema')
