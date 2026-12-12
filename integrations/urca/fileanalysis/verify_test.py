import json
import hashlib
from pathlib import Path
import shutil
import tempfile
import unittest

from verify import BASE, check_phase, read


class TestVerify(unittest.TestCase):
    def test_actual_canonical_result_survives_process_restart(self):
        config = read(BASE / 'selected-provider.json')
        first = check_phase(BASE / 'initial', config)
        restarted = check_phase(BASE / 'restarted', config)
        self.assertEqual(first, restarted)
        self.assertEqual(first['known_fact'], '32-bit argument XOR 0x51a1')
        self.assertEqual(first['cleanup'], 'confirmed')
        self.assertGreater(first['canonical_evidence_bytes'], 10000)

    def test_false_outcomes_and_analysis_facts_are_rejected(self):
        for section, field, value in [('outcomes', 'execution', 'unknown'), ('outcomes', 'retention', 'failed'), ('top', 'cleanup', 'unverified'), ('result', 'artifact_sha256', 'a' * 64), ('result', 'pseudocode', 'return 0;'), ('coverage', 'status', 'complete')]:
            with self.subTest(field=field), tempfile.TemporaryDirectory(prefix='urca-r2-receipt-') as directory:
                target = Path(directory)
                shutil.copytree(BASE / 'initial', target / 'initial')
                path = target / 'initial/initial.json'
                reply = read(path)
                op = reply['structuredContent']
                owner = op if section == 'top' else op['result']['relationship_coverage'] if section == 'coverage' else op[section]
                owner[field] = value
                path.write_text(json.dumps(reply))
                calls_path=target/'initial/calls.json'
                calls=read(calls_path)
                for call in calls:
                    if call['label']=='initial':
                        call['sdk_result_sha256']=hashlib.sha256(json.dumps(reply,ensure_ascii=False,separators=(',',':')).encode()).hexdigest()
                calls_path.write_text(json.dumps(calls))
                with self.assertRaises(AssertionError):
                    check_phase(target / 'initial', read(BASE / 'selected-provider.json'))


if __name__ == '__main__':
    unittest.main()
