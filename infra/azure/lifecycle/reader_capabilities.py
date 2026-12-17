"""Read-only proof of the separately approved, exact compatible host installation."""
from pathlib import Path

from node_state import RecoveryRequired
from reader_package import CAP, FORMATS, NODE_MODULES, APP_MODULES, capability

CAPABILITIES = Path('/') / CAP
PREFIX = Path('/usr/local/libexec/astra')
CRITICAL_APP = {name + '.py' for name in APP_MODULES} | {'policy.py', 'transport.py', 'components.lock.json'}
CRITICAL_NODE = {name + '.py' for name in NODE_MODULES}


def require_v2(path=None, *, root=Path('/'), role='app'):
    if path is not None and path != root / CAP:
        raise RecoveryRequired('unexpected host capability location')
    try:
        return capability(root, role)
    except (OSError, ValueError, KeyError, TypeError) as error:
        raise RecoveryRequired('verified compatible host readers required before v2 selection') from error


def require_v3(path=None, *, root=Path('/'), role='app'):
    value=require_v2(path,root=root,role=role)
    if value['format'] not in (2,3,4,5,6,7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v3+json' not in value['formats']:
        raise RecoveryRequired('verified V3 host readers required before V3 selection')
    return value


def require_v4(path=None, *, root=Path('/'), role='app'):
    value = require_v3(path, root=root, role=role)
    if value['format'] not in (3,4,5,6,7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v4+json' not in value['formats']:
        raise RecoveryRequired('verified format3 host readers required before V4 selection')
    return value


def require_v5(path=None, *, root=Path('/'), role='app'):
    value = require_v4(path, root=root, role=role)
    if value['format'] not in (4,5,6,7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v5+json' not in value['formats']:
        raise RecoveryRequired('verified format4 host readers required before V5 selection')
    return value


def require_v6(path=None, *, root=Path('/'), role='app'):
    value = require_v5(path, root=root, role=role)
    if value['format'] not in (5,6,7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v6+json' not in value['formats']:
        raise RecoveryRequired('verified format5 host readers required before V6 selection')
    return value


def require_v7(path=None, *, root=Path('/'), role='app'):
    value = require_v6(path, root=root, role=role)
    if value['format'] not in (6,7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v7+json' not in value['formats']:
        raise RecoveryRequired('verified format6 host readers required before V7 selection')
    return value


def require_v8(path=None, *, root=Path('/'), role='app'):
    value = require_v7(path, root=root, role=role)
    if value['format'] not in (7,8,9,10,11,12,13) or 'application/vnd.astracode.release.v8+json' not in value['formats']:
        raise RecoveryRequired('verified format7 host readers required before V8 selection')
    return value


def require_v9(path=None, *, root=Path('/'), role='app'):
    value = require_v8(path, root=root, role=role)
    if value['format'] not in (8,9,10,11,12,13) or 'application/vnd.astracode.release.v9+json' not in value['formats']:
        raise RecoveryRequired('verified format8 host readers required before V9 selection')
    return value


def require_v10(path=None, *, root=Path('/'), role='app'):
    value = require_v9(path, root=root, role=role)
    if value['format'] not in (9,10,11,12,13) or 'application/vnd.astracode.release.v10+json' not in value['formats']:
        raise RecoveryRequired('verified format9 host readers required before V10 selection')
    return value


def require_v11(path=None, *, root=Path('/'), role='app'):
    value = require_v10(path, root=root, role=role)
    if value['format'] not in (10,11,12,13) or 'application/vnd.astracode.release.v11+json' not in value['formats']:
        raise RecoveryRequired('verified format10 host readers required before V11 selection')
    return value


def require_v12(path=None, *, root=Path('/'), role='app'):
    value = require_v11(path, root=root, role=role)
    if value['format'] not in (11,12,13) or 'application/vnd.astracode.release.v12+json' not in value['formats']:
        raise RecoveryRequired('verified format11 host readers required before V12 selection')
    return value


def require_v13(path=None, *, root=Path('/'), role='app'):
    value = require_v12(path, root=root, role=role)
    if value['format'] not in (12,13) or 'application/vnd.astracode.release.v13+json' not in value['formats']:
        raise RecoveryRequired('verified format12 host readers required before V13 selection')
    return value


def require_v14(path=None, *, root=Path('/'), role='app'):
    value = require_v13(path, root=root, role=role)
    if value['format'] != 13 or 'application/vnd.astracode.release.v14+json' not in value['formats']:
        raise RecoveryRequired('verified format13 host readers required before V14 selection')
    return value
