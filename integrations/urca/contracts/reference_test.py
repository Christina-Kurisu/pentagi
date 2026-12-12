import copy
import hashlib
import json
from pathlib import Path
import unittest

from reference import page,transition

BASE=Path(__file__).resolve().parents[3]/'urca/contracts/v0'


class ReferenceTest(unittest.TestCase):
    def test_reference_transition_lifecycle_and_independent_outcomes(self):
        initial={'phase':'pending','execution':'not_started','semantic':'unavailable','retention':'pending','quarantined':False,'cancel_requested':False,'error':None}
        original=copy.deepcopy(initial)
        fenced=transition(initial,'fence')
        self.assertEqual(fenced,{**initial,'phase':'fenced','execution':'unknown'})
        completed=transition(fenced,'complete')
        self.assertEqual(completed,{**initial,'phase':'terminal','execution':'completed','semantic':'available','retention':'retained'})
        self.assertEqual(transition(completed,'delivery_lost'),completed)
        self.assertEqual(transition(completed,'restart'),completed)
        self.assertEqual(transition(initial,'restart'),{**initial,'phase':'terminal','error':'interrupted'})
        unknown=transition(fenced,'restart')
        self.assertEqual(unknown,{**fenced,'phase':'terminal','quarantined':True,'error':'continuity_failed'})
        self.assertEqual(transition(fenced,'provider_unknown'),unknown)
        self.assertEqual(transition(fenced,'commit_failed'),unknown)
        self.assertEqual(transition(initial,'cancel'),{**initial,'phase':'terminal','cancel_requested':True,'error':'cancelled'})
        self.assertEqual(transition(fenced,'cancel'),{**fenced,'cancel_requested':True,'quarantined':True})
        self.assertEqual(transition(fenced,'retention_failed'),{**completed,'retention':'failed','error':'retention_failed'})
        self.assertEqual(transition(unknown,'reconcile'),{**unknown,'quarantined':False})
        for value,event in [(completed,'fence'),(unknown,'complete'),(initial,'complete'),(initial,'reconcile'),({**initial,'quarantined':True},'fence'),(initial,'unsupported')]:
            with self.subTest(event):
                with self.assertRaisesRegex(ValueError,'^invalid_transition$'):transition(value,event)
        self.assertEqual(initial,original)

    def test_reference_page_exact_original_bytes_and_digest(self):
        vector=json.loads((BASE/'fixtures/evidence-vectors.json').read_text())
        data=vector['record_text'].encode()
        self.assertEqual(len(data),258)
        self.assertEqual(hashlib.sha256(data).hexdigest(),'73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6')
        import base64
        returned=b''
        for expected in vector['pages']:
            result=page(data,int(expected['offset_bytes']),24,vector['content_sha256'],vector['content_sha256'])
            self.assertEqual(result,{'data_base64':expected['data_base64'],'next_offset_bytes':expected['next_offset_bytes'],'eof':expected['next_offset_bytes'] is None})
            returned+=base64.b64decode(result['data_base64'])
        self.assertEqual(returned,data)
        self.assertEqual(page(data,258,1,None,vector['content_sha256']),{'data_base64':'','next_offset_bytes':None,'eof':True})
        for offset,limit,digest,code in [(0,1,'0'*64,'digest_mismatch'),(259,1,None,'range_invalid'),(0,16385,None,'range_invalid')]:
            with self.assertRaisesRegex(ValueError,'^'+code+'$'):page(data,offset,limit,digest,vector['content_sha256'])
