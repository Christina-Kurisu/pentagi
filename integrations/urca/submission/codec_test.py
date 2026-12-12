import copy
import hashlib
import json
import unittest

from cases import DATA
from codec import Refused, commitment, encode_value
from contracts import wire


class CodecTest(unittest.TestCase):
    def test_codec_encode_value_literal_grammar(self):
        for case in DATA['primitive_vectors']:
            with self.subTest(case['id']):
                if 'error' in case:
                    with self.assertRaisesRegex(Refused, '^' + case['error'] + '$'):
                        encode_value(case['value'])
                else:
                    encoded = encode_value(case['value'])
                    self.assertEqual(encoded, bytes.fromhex(case['expected_hex']))
                    self.assertEqual(encoded, case['expected_utf8'].encode())
                    self.assertEqual(hashlib.sha256(encoded).hexdigest(), case['expected_sha256'])
        for value, code in [({'a':'\ud800'}, 'codec_unicode_scalar'), ({'\ud800':None}, 'codec_unicode_scalar'), ({1:None}, 'codec_object_key')]:
            with self.subTest(code):
                with self.assertRaisesRegex(Refused, '^' + code + '$'):
                    encode_value(value)

    def test_codec_commitment_literal_normalization_bytes_and_digest(self):
        for case in DATA['codec_vectors']:
            with self.subTest(case['id']):
                origin = copy.deepcopy(case['origin'])
                before = copy.deepcopy(origin)
                result = commitment(json.dumps(case['request'], ensure_ascii=False).encode(), origin)
                self.assertEqual(result['document'], case['expected_document'])
                self.assertEqual(result['intent_bytes'], bytes.fromhex(case['expected_hex']))
                self.assertEqual(result['intent_bytes'], case['expected_utf8'].encode())
                self.assertEqual(result['intent_sha256'], case['expected_sha256'])
                self.assertEqual(origin, before)

    def test_codec_commitment_requires_strict_original_json(self):
        case = DATA['codec_vectors'][0]
        raw = json.dumps(case['request'])
        for text, code in [(raw.replace('"client_operation_key":', '"client_operation_key":"forged", "client_operation_key":', 1), 'duplicate_key'), (raw + '{}', 'syntax'), (raw[:-1] + ',"bounds":{"operation_timeout_ms":1.0}}', 'number_lexeme')]:
            with self.subTest(code):
                with self.assertRaisesRegex(wire.WireError, '^' + code + '$'):
                    commitment(text.encode(), case['origin'])
