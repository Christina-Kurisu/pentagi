import hashlib
import json
import os
from pathlib import Path
import shutil
import tempfile
import unittest

from check import check

CAPTURE = Path(os.environ['R1_CAPTURE_DIR']) if 'R1_CAPTURE_DIR' in os.environ else Path(__file__).resolve().parents[3] / 'integrations/urca/evidence/r1/actual'
TARGET = 'C:\\Users\\test\\Downloads\\pentagi-rea-observe-x64.exe'


class TestCheck(unittest.TestCase):
    def test_real_capture_has_the_known_source_fact_and_owned_cleanup(self):
        result = check(CAPTURE, TARGET)
        self.assertEqual(result['verified_fact'], '32-bit argument XOR 0x51a1')
        self.assertEqual(result['artifact_sha256'], '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1')
        self.assertTrue(result['retained_evidence_read'])
        self.assertTrue(result['owned_cleanup_confirmed_by_provider'])
        self.assertIsNone(result['engine_version'])

    def test_changed_semantics_are_rejected_even_with_matching_capture_checksums(self):
        cases = [
            ('open.json', ['structuredContent', 'result', 'sha256'], '0' * 64),
            ('analysis.json', ['structuredContent', 'provider', 'id'], 'other-provider'),
            ('analysis.json', ['structuredContent', 'normalized_result', 'pseudocode'], 'return 0;'),
            ('analysis.json', ['structuredContent', 'normalized_result', 'assembly', 1], '0x140001002: xor eax, 1'),
            ('analysis.json', ['structuredContent', 'analysis_profile', 'parameters', 'engine_version'], 'invented-version'),
            ('analysis.json', ['structuredContent', 'relationship_coverage', 'status'], 'complete'),
            ('retained-summary.json', ['structuredContent', 'normalized_result', 'parent_evidence_id'], 'ev_other'),
            ('retained-summary.json', ['structuredContent', 'normalized_result', 'summary', 'counts', 'callers'], 0),
            ('close.json', ['structuredContent', 'result'], {'not_closed': True}),
            ('after.json', ['structuredContent', 'result', 'open'], True),
            ('cleanup.json', ['owned_target_released'], False),
        ]
        for name, keys, replacement in cases:
            with self.subTest(file=name, field=keys):
                with tempfile.TemporaryDirectory(prefix='r1-receipt-test-') as directory:
                    target = Path(directory) / 'capture'; shutil.copytree(CAPTURE, target)
                    file = target / name; value = json.loads(file.read_text()); parent = value
                    for key in keys[:-1]:
                        parent = parent[key]
                    parent[keys[-1]] = replacement; file.write_text(json.dumps(value))
                    if name not in ['cleanup.json']:
                        calls_path = target / 'calls.json'; calls = json.loads(calls_path.read_text())
                        row = next(row for row in calls if row['label'] + '.json' == name)
                        row['response_sha256'] = hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(',', ':')).encode()).hexdigest()
                        calls_path.write_text(json.dumps(calls))
                    with self.assertRaises(AssertionError):
                        check(target, TARGET)

    def test_changed_capture_bytes_are_rejected(self):
        with tempfile.TemporaryDirectory(prefix='r1-capture-test-') as directory:
            target = Path(directory) / 'capture'; shutil.copytree(CAPTURE, target)
            file = target / 'analysis.json'; value = json.loads(file.read_text()); value['unverified_extra'] = 'changed'; file.write_text(json.dumps(value))
            with self.assertRaisesRegex(AssertionError, 'captured response changed'):
                check(target, TARGET)


if __name__ == '__main__':
    unittest.main()
