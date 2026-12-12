import json
from pathlib import Path
import shutil
import tempfile
import unittest

from verify import BASE, check_lifecycle, predecessor_checks


class TestVerify(unittest.TestCase):
    def test_saved_lifecycle_keeps_uncertainty_and_preserves_historical_inputs(self):
        self.assertTrue(check_lifecycle(BASE).startswith('fo-'))
        self.assertEqual(predecessor_checks(), 2338)

    def test_false_execution_replay_and_history_submission_are_rejected(self):
        for label, field, value in [('lost-response', 'execution', 'completed'), ('after-restart', 'execution', 'not_started'), ('history-submit', 'code', 'accepted')]:
            with self.subTest(label=label), tempfile.TemporaryDirectory(prefix='r4-receipt-control-') as directory:
                target = Path(directory)
                shutil.copytree(BASE / 'lifecycle', target / 'lifecycle')
                for name in ['lifecycle.json', 'offline-history.json']:
                    shutil.copyfile(BASE / name, target / name)
                path = target / 'lifecycle' / (label + '.json')
                data = json.loads(path.read_text())
                owner = data['operation']['error'] if field == 'code' else data['operation']['outcomes']
                owner[field] = value
                path.write_text(json.dumps(data))
                with self.assertRaises(AssertionError):
                    check_lifecycle(target)
