"""Validate Social OpenAPI, strict fixtures and command/privacy negatives."""
import json
import sys
from pathlib import Path
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT202012
root = Path(__file__).resolve().parent
registry = Registry()
for name in ('common', 'delivery', 'social'):
    path = root / (name + '.openapi.json')
    doc = json.loads(path.read_text())
    validate(doc, base_uri=path.as_uri())
    registry = registry.with_resource(path.as_uri(), Resource.from_contents(doc, default_specification=DRAFT202012))
spec = json.loads((root / 'social.openapi.json').read_text())
uri = (root / 'social.openapi.json').as_uri()
def check(name):
    return Draft202012Validator({'$id': uri, '$ref': '#/components/schemas/'+name, 'components': spec['components']}, registry=registry)
fixtures = json.loads((root / 'fixtures/social.json').read_text())
if len(sys.argv) > 1:
    fixtures += json.loads(Path(sys.argv[1]).read_text())
for f in fixtures:
    check(f['schema']).validate(f['body'])
    assert not check(f['schema']).is_valid(dict(f['body'], actor_id='forged'))
for body in ({'action':'accept'}, {'action':'follow','actor_id':'a'*32}, {'action':'accept','request_id':'b'*31}, {'action':'send','request_id':None}, {'action':'follow','request_id':'a'*32}):
    assert not check('Command').is_valid(body)
assert check('Command').is_valid({'action':'accept','request_id':'a'*32})
assert check('Command').is_valid({'action':'send'})
assert not check('Privacy').is_valid({'friend_requests':'everyone','presence':'everyone'})
assert len(spec['paths']) == 11
print('PASS Social OpenAPI, strict envelopes, pagination, command and privacy negatives')
