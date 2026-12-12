import copy
import unittest
from unittest.mock import Mock, patch

from cases import DATA, FIXTURE, scene
from reference import evaluate


class ReferenceTest(unittest.TestCase):
    def test_reference_evaluate_scope_continuity_and_ordering(self):
        for case in DATA['semantic_cases']:
            with self.subTest(case['id']):
                value = scene(case)
                before = copy.deepcopy(value)
                self.assertEqual(evaluate(value), case['expected'])
                self.assertEqual(value, before)

    def test_reference_evaluate_compares_bytes_when_hashes_collide(self):
        value = copy.deepcopy(FIXTURE)
        value['intent_rows'] = [value['existing_row']]
        value['intent_rows'][0]['intent_sha256'] = '0' * 64
        value['request']['context']['context_revision'] = '4'
        with patch('reference.hashlib.sha256', return_value=Mock(hexdigest=lambda:'0' * 64)):
            self.assertEqual(evaluate(value), {'decision':'intent_conflict', 'intent_slots_delta':0, 'provider_calls':0, 'lookups':['issuer_subject_project_key']})
