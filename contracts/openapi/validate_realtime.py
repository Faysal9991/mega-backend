"""Personal WSS/REST contract and strict synthetic protocol fixtures."""
import json
from pathlib import Path
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent
registry=Registry()
for name in ('common','wallet','live','delivery','realtime'):
 path=root/(name+'.openapi.json');doc=json.loads(path.read_text());validate(doc,base_uri=path.as_uri());registry=registry.with_resource(path.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'realtime.openapi.json').read_text());uri=(root/'realtime.openapi.json').as_uri()
def check(name):return Draft202012Validator({'$id':uri,'$ref':'#/components/schemas/'+name,'components':spec['components']},registry=registry)
fixtures=json.loads((root/'fixtures/realtime.json').read_text())
for f in fixtures:
 check(f['schema']).validate(f['body'])
 assert not check(f['schema']).is_valid(dict(f['body'],actor_id='untrusted'))
for body in ({'type':'wallet.transfer'},{'type':'ack'},{'type':'auth','access_token':None},{'type':'ping','notification_id':'a'*32}):
 assert not any(check(name).is_valid(body) for name in ('AuthFrame','AckFrame','ControlFrame'))
print('PASS personal WSS/REST OpenAPI, strict protocol/own-private fixtures and mutation negatives')
