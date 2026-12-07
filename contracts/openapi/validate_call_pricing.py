"""Strict pricing, disabled monetary gate and private receipt contracts."""
import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator,validators,ValidationError
from openapi_spec_validator import validate
from referencing import Registry,Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent;registry=Registry()
for name in ('common','call_pricing'):
 p=root/(name+'.openapi.json');doc=json.loads(p.read_text());validate(doc,base_uri=p.as_uri());registry=registry.with_resource(p.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'call_pricing.openapi.json').read_text());uri=(root/'call_pricing.openapi.json').as_uri()
def integer(v,on,value,schema):
 if on and (not isinstance(value,int) or isinstance(value,bool)):yield ValidationError('exact integer required')
def byte_length(v,bounds,value,schema):
 if isinstance(value,str) and len(value.encode())>bounds['max']:yield ValidationError('UTF8 byte limit')
Contract=validators.extend(Draft202012Validator,{'x-integer-json-token':integer,'x-utf8-byte-length':byte_length})
def check(n):return Contract({'$id':uri,'$ref':'#/components/schemas/'+n,'components':spec['components']},registry=registry)
fixtures=json.loads((root/'fixtures/call_pricing.json').read_text())
if len(sys.argv)>1:fixtures+=json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:check(f['schema']).validate(f['body']);assert not check(f['schema']).is_valid(dict(f['body'],actor_id='c'*32))
valid=fixtures[0]['body']
for body in [dict(valid,rate_units_per_minute=-1),dict(valid,rate_units_per_minute=1.0),dict(valid,charges_enabled=True),dict(valid,payer_id='a'*32),dict(valid,rounding='ceil'),dict(valid,unit='diamonds'),dict(valid,rate_units_per_minute=2**63),dict(valid,charges_requested=None)]:assert not check('PriceChange').is_valid(body)
assert not check('Intent').is_valid(dict(fixtures[1]['body'],status='settled'))
assert len(spec['paths'])==5 and sum(len(v) for v in spec['paths'].values())==6
print('PASS Call pricing OpenAPI, strict metadata/int64, no monetary override/settlement, public privacy and actual receipt fixtures')
