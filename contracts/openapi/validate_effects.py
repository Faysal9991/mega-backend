"""Rocket contracts: exact metadata only, no client financial or actor assertions."""
import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator,validators,ValidationError
from openapi_spec_validator import validate
from referencing import Registry,Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent;registry=Registry()
for name in ('common','effects','delivery'):
 p=root/(name+'.openapi.json');doc=json.loads(p.read_text());validate(doc,base_uri=p.as_uri());registry=registry.with_resource(p.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'effects.openapi.json').read_text());uri=(root/'effects.openapi.json').as_uri()
def integer(v,on,value,schema):
 if on and (not isinstance(value,int) or isinstance(value,bool)):yield ValidationError('exact integer token')
def byte_length(v,bounds,value,schema):
 if isinstance(value,str) and len(value.encode())>bounds['max']:yield ValidationError('UTF8 byte bound')
Contract=validators.extend(Draft202012Validator,{'x-utf8-byte-length':byte_length,'x-integer-json-token':integer})
def check(n):return Contract({'$id':uri,'$ref':'#/components/schemas/'+n,'components':spec['components']},registry=registry,format_checker=Draft202012Validator.FORMAT_CHECKER)
fixtures=json.loads((root/'fixtures/effects.json').read_text())
if len(sys.argv)>1:fixtures+=json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:check(f['schema']).validate(f['body'])
change=fixtures[0]['body'];trigger=fixtures[1]['body']
for bad in [dict(change,actor_id='a'*32),dict(change,diamond_price=1),dict(change,duration_ms=30001),dict(change,duration_ms=1.5),dict(change,format='svg'),dict(change,triggers=['gift'])]:assert not check('Change').is_valid(bad)
assert not check('Trigger').is_valid(dict(trigger,category='gift'));assert not check('Trigger').is_valid(dict(trigger,category='scheduled_event'));assert not check('Trigger').is_valid(dict(trigger,actor_id='a'*32))
media=Contract({'$ref':(root/'delivery.openapi.json').as_uri()+'#/components/schemas/UploadRequest'},registry=registry)
for mime in ('image/png','image/gif','application/x-svga'):assert media.is_valid({'purpose':'room_effect','content_type':mime,'size_bytes':100,'sha256':'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='})
assert not media.is_valid({'purpose':'room_effect','content_type':'image/svg+xml','size_bytes':100,'sha256':'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='})
assert len(spec['paths'])==5
print('PASS Rocket/effects OpenAPI, bounded strict metadata, actor/payment negatives and existing media format contracts')
