"""Validate Messenger OpenAPI, strict fixtures and command/privacy negatives."""
import json
import sys
from pathlib import Path
from jsonschema import Draft202012Validator, validators, ValidationError
from openapi_spec_validator import validate
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT202012
root = Path(__file__).resolve().parent
registry = Registry()
for name in ('common', 'delivery', 'capabilities', 'messenger'):
    path = root / (name + '.openapi.json')
    doc = json.loads(path.read_text())
    validate(doc, base_uri=path.as_uri())
    registry = registry.with_resource(path.as_uri(), Resource.from_contents(doc, default_specification=DRAFT202012))
spec = json.loads((root / 'messenger.openapi.json').read_text())
uri = (root / 'messenger.openapi.json').as_uri()
def byte_length(validator,bounds,value,schema):
    if isinstance(value,str) and len(value.encode('utf-8'))>bounds['max']:
        yield ValidationError('UTF8 byte limit')
def exact_integer(validator,enabled,value,schema):
    if enabled and (not isinstance(value,int) or isinstance(value,bool)):
        yield ValidationError('exact integer token required')
Contract=validators.extend(Draft202012Validator,{'x-utf8-byte-length':byte_length,'x-integer-json-token':exact_integer})
def check(name):
    return Contract({'$id': uri, '$ref': '#/components/schemas/'+name, 'components': spec['components']}, registry=registry)
fixtures = json.loads((root / 'fixtures/messenger.json').read_text())
if len(sys.argv) > 1:
    fixtures += json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:
    check(f['schema']).validate(f['body'])
    assert not check(f['schema']).is_valid(dict(f['body'], actor_id='forged'))
for body in ({'action':'send'}, {'action':'send','text':'hello','actor_id':'a'*32}, {'action':'edit','message_id':'a'*32,'text':'x'}, {'action':'send','text':None}, {'action':'react','message_id':'a'*32,'emoji':'forged'}, {'action':'seen','through_seq':0}):
    assert not check('Command').is_valid(body)
assert check('Command').is_valid({'action':'send','text':'বাংলা 😀'})
assert check('Command').is_valid({'action':'send','asset_id':'a'*32})
assert check('Command').is_valid({'action':'seen','through_seq':1})
assert len(spec['paths']) == 7
print('PASS Messenger OpenAPI, strict Unicode/command/envelope/typing/privacy fixtures and authorization-field negatives')

assert not check('Command').is_valid({'action':'send','text':' '*3})
assert not check('Command').is_valid({'action':'send','text':'ক'*2000})
assert not check('Command').is_valid({'action':'send','text':'x','through_seq':0})

upload=Contract({'$ref':(root/'delivery.openapi.json').as_uri()+'#/components/schemas/UploadRequest'},registry=registry)
valid={'purpose':'messenger_image','content_type':'image/png','size_bytes':100,'sha256':'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='}
assert upload.is_valid(valid)
assert not upload.is_valid(dict(valid,content_type='audio/ogg'))
assert not upload.is_valid(dict(valid,content_type='image/gif'))

rt=json.loads((root/'realtime.openapi.json').read_text())
assert rt['components']['schemas']['MessengerTypingFrame']==spec['components']['schemas']['TypingFrame']
