import copy
import unittest

from cases import DATA, scene
from reference import evaluate


class ReferenceTest(unittest.TestCase):
    def test_reference_evaluate_authority_and_management(self):
        for case in DATA['semantic_cases']:
            with self.subTest(case['id']):
                value = scene(case)
                before = copy.deepcopy(value)
                self.assertEqual(evaluate(case['kind'], value), case['expected'])
                self.assertEqual(value, before)
