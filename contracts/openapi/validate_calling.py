"""Validate calling operations, strict fixtures and privileged-input negatives."""
import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate
from referencing import Registry,Resource
from referencing.jsonschema import DRAFT202012
root=Path(__file__).resolve().parent
registry=Registry()
for name in ('common','calling'):
 path=root/(name+'.openapi.json');doc=json.loads(path.read_text());validate(doc,base_uri=path.as_uri());registry=registry.with_resource(path.as_uri(),Resource.from_contents(doc,default_specification=DRAFT202012))
spec=json.loads((root/'calling.openapi.json').read_text());uri=(root/'calling.openapi.json').as_uri()
def check(name):return Draft202012Validator({'$id':uri,'$ref':'#/components/schemas/'+name,'components':spec['components']},registry=registry)
fixtures=json.loads((root/'fixtures/calling.json').read_text())
if len(sys.argv)>1:fixtures+=json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:
 check(f['schema']).validate(f['body']);assert not check(f['schema']).is_valid(dict(f['body'],actor_id='a'*32))
for name,body in [('Start',{'conversation_id':'a'*32,'call_type':'screen'}),('Command',{'action':'connected'}),('Command',{'action':'accept','session_id':'a'*32}),('Empty',{'identity':'forged'}),('Report',{'reason':None}),('Start',{'conversation_id':None,'call_type':'audio'})]:assert not check(name).is_valid(body)
assert len(spec['paths'])==6
assert sum(len(v) for v in spec['paths'].values())==7
print('PASS Calling OpenAPI, fixtures, actor/device/provider-state injection negatives and operation coverage')
