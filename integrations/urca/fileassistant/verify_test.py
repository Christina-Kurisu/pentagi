import copy
import json
from pathlib import Path
import shutil
import tempfile
import unittest

from verify import BASE, check_browser, check_canonical, read


class TestVerify(unittest.TestCase):
    def test_real_browser_and_retained_source_have_the_same_evidence(self):
        browser = check_browser(BASE / 'browser')
        canonical = check_canonical(BASE / 'canonical', read(BASE / 'selected-provider.json'))
        self.assertEqual(browser['operation_ref'], canonical['operation_ref'])
        self.assertEqual(browser['evidence_ref'], canonical['evidence_ref'])
        self.assertEqual(browser['known_fact'], '32-bit argument XOR 0x51a1')

    def test_false_fact_missing_citation_and_repeated_analysis_are_rejected(self):
        for mode in ['false fact', 'missing citation', 'repeated analysis', 'missing access denial']:
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(prefix='r3-receipt-control-') as directory:
                target = Path(directory) / 'browser'
                shutil.copytree(BASE / 'browser', target)
                first = read(target / 'first-turn.json')
                follow = read(target / 'follow-up.json')
                receipt = read(target / 'browser.json')
                if mode == 'false fact':
                    first['turns'][0]['steps'][0]['operation']['result']['pseudocode'] = 'return 0;'
                elif mode == 'missing citation':
                    follow['turns'][1]['answer'] = 'The retained function XORs with 0x51a1.'
                elif mode == 'repeated analysis':
                    follow['turns'][1]['steps'] = [copy.deepcopy(follow['turns'][0]['steps'][0])]
                else:
                    receipt['cross_flow_refused'] = 200
                for name, value in [('first-turn.json', first), ('follow-up.json', follow), ('browser.json', receipt)]:
                    (target / name).write_text(json.dumps(value))
                with self.assertRaises(AssertionError):
                    check_browser(target)


if __name__ == '__main__':
    unittest.main()
