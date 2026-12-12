import base64
import copy
import hashlib


def transition(state,event):
    value=copy.deepcopy(state)
    phase=value['phase']
    if event=='delivery_lost':return value
    if event=='restart':
        if phase=='pending':value.update(phase='terminal',execution='not_started',error='interrupted')
        elif phase=='fenced':value.update(phase='terminal',execution='unknown',quarantined=True,error='continuity_failed')
    elif event=='cancel':
        value['cancel_requested']=True
        if phase=='pending':value.update(phase='terminal',execution='not_started',error='cancelled')
        elif phase=='fenced':value['quarantined']=True
    elif event=='fence':
        if phase!='pending' or value['cancel_requested'] or value['quarantined']:raise ValueError('invalid_transition')
        value.update(phase='fenced',execution='unknown')
    elif event in ('complete','retention_failed'):
        if phase!='fenced':raise ValueError('invalid_transition')
        value.update(phase='terminal',execution='completed',semantic='available',retention='retained' if event=='complete' else 'failed',quarantined=False,error=None if event=='complete' else 'retention_failed')
    elif event in ('provider_unknown','commit_failed'):
        if phase!='fenced':raise ValueError('invalid_transition')
        value.update(phase='terminal',execution='unknown',quarantined=True,error='continuity_failed')
    elif event=='reconcile':
        if phase!='terminal' or not value['quarantined']:raise ValueError('invalid_transition')
        value['quarantined']=False
    else:raise ValueError('invalid_transition')
    return value


def page(data,offset,limit,expected,actual):
    if expected is not None and expected!=actual:raise ValueError('digest_mismatch')
    if hashlib.sha256(data).hexdigest()!=actual:raise ValueError('unavailable')
    if not 0<=offset<=len(data) or not 1<=limit<=16384:raise ValueError('range_invalid')
    end=min(offset+limit,len(data))
    return {'data_base64':base64.b64encode(data[offset:end]).decode(),'next_offset_bytes':None if end==len(data) else str(end),'eof':end==len(data)}
