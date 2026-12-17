"""Structured network evidence; execution errors are never security denials."""
import json

def classify(process, expected):
    if process.returncode != 0:
        raise RuntimeError('Probe execution failed (exit '+str(process.returncode)+')')
    try:
        value=json.loads(process.stdout)
    except (ValueError,TypeError) as error:
        raise RuntimeError('Structured probe result unavailable') from error
    if (set(value)!={'kind','reason','status','elapsed_ms'} or type(value['elapsed_ms'])!=int
            or value['elapsed_ms']<0 or type(value['status'])!=int):
        raise ValueError('Invalid probe evidence')
    network=(value['kind']=='network_denial' and value['status']==0
             and value['reason'] in {'timeout','refused','reset','unreachable'})
    http=(value['kind']=='http' and value['reason']=='response' and 100<=value['status']<=599)
    if expected=='network' and network:return value
    if expected=='http' and http:return value
    if expected=='operator-denial' and (network or (http and value['status']==403)):return value
    raise AssertionError('Expected '+expected+', observed '+str(value))

class WorkloadProbeError(RuntimeError):
    def __init__(self,diagnostic):
        self.diagnostic=diagnostic
        super().__init__('Workload management probe failed; primary structured diagnostic retained')

def management_failure(command,process):
    """Only fixed probe commands may publish output; never generic exec payloads."""
    assert 'workload-probe' in command
    import datetime
    allowed={'status','mode','metrics_service','health_status','metrics_status','endpoints','error_category'}
    endpoint_keys={'endpoint','http_status','content_type','content_encoding','auto_decompressed','error_category','error_message','elapsed_ms','fixture_sample_count','unique_slots','body_bytes','observed_at','required_families','identity_verified','valid_exposition'}
    raw=process.stdout or ''
    if isinstance(raw,bytes):raw=raw.decode('utf-8',errors='replace')
    # kubectl may emit a final exit-status line after the JSON object.
    try:
        decoded,_=json.JSONDecoder().raw_decode(raw.lstrip())
        value={k:v for k,v in decoded.items() if k in allowed}
        value['endpoints']=[{k:v for k,v in row.items() if k in endpoint_keys and k!='error_message'} for row in value.get('endpoints',[])]
    except (ValueError,TypeError,AttributeError):value={'status':'BLOCKED','diagnostic':'structured probe output unavailable'}
    stderr=process.stderr or ''
    if isinstance(stderr,bytes):stderr=stderr.decode('utf-8',errors='replace')
    stderr=stderr.strip()
    # The only publishable stderr is kubectl's fixed termination status. Other
    # runtime text can include arbitrary payloads and is explicitly withheld.
    import re
    sanitized=stderr if re.fullmatch(r'command terminated with exit code [0-9]+',stderr) else ('[untrusted stderr omitted]' if stderr else '')
    return dict(command=list(command),exit_status=process.returncode,stdout=json.dumps(value),stderr=sanitized,
                endpoint_diagnostics=value.get('endpoints',[]),observed_at_utc=datetime.datetime.now(datetime.timezone.utc).isoformat())
