"""Validate scheduled events, strict commands, UTC instants and actual API fixtures."""
import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator,validators,ValidationError
from openapi_spec_validator import validate
from referencing import Registry,Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent;registry=Registry()
for name in ('common','events','delivery'):
 p=root/(name+'.openapi.json');doc=json.loads(p.read_text());validate(doc,base_uri=p.as_uri());registry=registry.with_resource(p.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'events.openapi.json').read_text());uri=(root/'events.openapi.json').as_uri()
def byte_length(v,bounds,value,schema):
 if isinstance(value,str) and len(value.encode())>bounds['max']:yield ValidationError('UTF8 byte bound')
def integer(v,on,value,schema):
 if on and (not isinstance(value,int) or isinstance(value,bool)):yield ValidationError('exact integer token')
Contract=validators.extend(Draft202012Validator,{'x-utf8-byte-length':byte_length,'x-integer-json-token':integer})
def check(n):return Contract({'$id':uri,'$ref':'#/components/schemas/'+n,'components':spec['components']},registry=registry,format_checker=Draft202012Validator.FORMAT_CHECKER)
fixtures=json.loads((root/'fixtures/events.json').read_text())
if len(sys.argv)>1:fixtures+=json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:
 check(f['schema']).validate(f['body'])
 if f['schema']!='NotificationPayload':assert not check(f['schema']).is_valid(dict(f['body'],actor_id='a'*32))
 else:
  for private_field in ('title','description','poster_asset_id','token','room_credentials'):assert not check(f['schema']).is_valid(dict(f['body'],**{private_field:'private'}))
for body in ({'action':'start','expected_revision':1,'room_id':'a'*32,'target_id':'b'*32},{'action':'rsvp','rsvp':'going','expected_revision':1},{'action':'publish','expected_revision':1.0},{'action':'create','details':None}):assert not check('Command').is_valid(body)
assert not check('Command').is_valid({'action':'slot','slot_title':'ক'*43,'slot_starts_at':'2026-12-10T18:00:00','duration_minutes':121,'slot_capacity':1})
media=Contract({'$ref':(root/'delivery.openapi.json').as_uri()+'#/components/schemas/UploadRequest'},registry=registry)
image={'purpose':'event_poster','content_type':'image/png','size_bytes':100,'sha256':'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='};assert media.is_valid(image);assert not media.is_valid(dict(image,content_type='image/gif'))
assert len(spec['paths'])==9
print('PASS Events OpenAPI/strict command shapes/Unicode/timezone/private poster and supplied response fixtures')
