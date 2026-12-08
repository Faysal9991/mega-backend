"""Validate Feed strict contracts, Unicode/privacy and safe Media purpose boundaries."""
import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator,validators,ValidationError
from openapi_spec_validator import validate
from referencing import Registry,Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent;registry=Registry()
for name in ('common','feed','delivery'):
 p=root/(name+'.openapi.json');doc=json.loads(p.read_text());validate(doc,base_uri=p.as_uri());registry=registry.with_resource(p.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'feed.openapi.json').read_text());uri=(root/'feed.openapi.json').as_uri()
def byte_length(v,bounds,value,schema):
 if isinstance(value,str) and len(value.encode())>bounds['max']:yield ValidationError('UTF8 byte bound')
def integer(v,on,value,schema):
 if on and (not isinstance(value,int) or isinstance(value,bool)):yield ValidationError('exact integer token')
Contract=validators.extend(Draft202012Validator,{'x-utf8-byte-length':byte_length,'x-integer-json-token':integer})
def check(n):return Contract({'$id':uri,'$ref':'#/components/schemas/'+n,'components':spec['components']},registry=registry)
fixtures=json.loads((root/'fixtures/feed.json').read_text())
if len(sys.argv)>1:fixtures+=json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:check(f['schema']).validate(f['body']);assert not check(f['schema']).is_valid(dict(f['body'],actor_id='a'*32))
for body in ({'action':'react','emoji':'forged'},{'action':'comment','text':'x','actor_id':'a'*32},{'action':'delete','text':'x'},{'action':'edit','text':'x','visibility':'public','expected_revision':1.0}):assert not check('Command').is_valid(body)
assert not check('Create').is_valid({'text':'ক'*1366})
assert not check('Create').is_valid({'text':'  '})
assert not check('Create').is_valid({'image_ids':['a'*32]*2})
assert not check('Create').is_valid({'text':'x','public_url':'https://forged.invalid'})
media=Contract({'$ref':(root/'delivery.openapi.json').as_uri()+'#/components/schemas/UploadRequest'},registry=registry)
image={'purpose':'feed_image','content_type':'image/png','size_bytes':100,'sha256':'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='}
assert media.is_valid(image)
assert not media.is_valid(dict(image,content_type='image/gif'))
assert len(spec['paths'])==7
print('PASS Feed OpenAPI, strict Unicode/commands/actor injection negatives, private image purpose and supplied response fixtures')
