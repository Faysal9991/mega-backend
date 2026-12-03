#!/usr/bin/env python3
"""Run a check with literal, ignored, acknowledged isolated test DB settings.

No shell sourcing, connection strings, credentials in argv, or production fallbacks.
Usage: python3 tests/tools/run_isolated_db.py go test -tags=integration ...
"""
import os
from pathlib import Path
import sys

root = Path(__file__).resolve().parents[2]
values = {}
for raw in (root / '.env').read_text().splitlines():
    raw = raw.strip()
    if not raw or raw.startswith('#') or '=' not in raw:
        continue
    key, value = raw.split('=', 1)
    if not key.startswith(('TEST_DB_', 'TEST_MIGRATION_DB_')):
        continue
    value = value.strip()
    if len(value) > 1 and value[0] == value[-1] and value[0] in '\"\'':
        value = value[1:-1]
    if '\x00' in value or '\n' in value or '\r' in value:
        raise SystemExit('Invalid literal isolated test configuration; value withheld')
    values[key] = value
for prefix, role in [('TEST_DB_', 'biho_live_test_app'), ('TEST_MIGRATION_DB_', 'biho_live_test_migrator')]:
    if values.get(prefix + 'NAME') != 'biho_live_test' or values.get(prefix + 'USER') != role or values.get(prefix + 'SSLMODE') not in ('require', 'verify-full'):
        raise SystemExit('Exact isolated database, role and encrypted transport required')
if len(sys.argv) < 2:
    raise SystemExit('A check command is required')
os.environ.update(values)
os.environ['BIHO_INTEGRATION_ACK'] = 'biho_live_test'
os.chdir(root)
os.execvpe(sys.argv[1], sys.argv[1:], os.environ)
