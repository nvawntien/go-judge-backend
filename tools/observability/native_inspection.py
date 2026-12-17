"""Docker inspection has three states. Failure is never evidence of absence."""
import json
import re
from dataclasses import dataclass
from enum import Enum


class State(Enum):
    PRESENT = 'PRESENT'
    ABSENT = 'ABSENT'
    UNKNOWN = 'UNKNOWN'


@dataclass(frozen=True)
class Inspection:
    state: State
    value: dict | None = None
    error: str = ''


def inspect_resource(docker, kind, reference):
    assert kind in ('container', 'network', 'image')
    try:
        reply = docker(kind, 'inspect', reference, check=False, timeout=3)
        if reply.returncode == 0:
            values = json.loads(reply.stdout)
            if not isinstance(values, list) or len(values) != 1 or not isinstance(values[0], dict):
                raise ValueError('Expected one inspected object')
            value = values[0]
            if not isinstance(value.get('Id'), str) or not re.fullmatch(r'(sha256:)?[0-9a-f]{64}', value['Id']):
                raise ValueError('Invalid immutable identity')
            if kind == 'container' and not isinstance(value.get('Name'), str):
                raise ValueError('Missing container name')
            return Inspection(State.PRESENT, value)
        error = (reply.stderr or '').strip()
        name = re.escape(reference)
        patterns = [rf'(?:Error response from daemon: |Error: )?No such {kind}: {name}',
                    rf'(?:Error response from daemon: |Error: )?No such object: {name}']
        if kind == 'network':
            patterns.append(rf'(?:Error response from daemon: )?network {name} not found')
        if reply.returncode == 1 and (reply.stdout or '').strip() in ('', '[]') and any(re.fullmatch(p, error) for p in patterns):
            return Inspection(State.ABSENT)
        return Inspection(State.UNKNOWN, error=error or 'Unexpected inspection exit '+str(reply.returncode))
    except Exception as error:
        return Inspection(State.UNKNOWN, error=type(error).__name__+': '+str(error))
