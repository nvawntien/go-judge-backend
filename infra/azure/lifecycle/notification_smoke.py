"""Controlled Foundation-only acceptance; invoked only within the existing protected S2 rollout."""
import re,time
import release_profile as profiles
from node_state import RecoveryRequired
TABLES=frozenset({'event_receipts','effect_receipts','recipient_state','inbox_items','channel_deliveries','reminder_fact_aliases','delivery_attempts','attempt_evidence','digest_batches','digest_recipients','transport_dispositions'})
DELIVERY_TABLES = TABLES | {'notification_email_candidate_state'}
SUPPORTED_SCHEMAS = frozenset({2, 3, 4, 5})


def verify_snapshot(value, expected_schema=2):
    if (
        type(expected_schema) is not int
        or expected_schema not in SUPPORTED_SCHEMAS
        or type(value.get('schema_version')) is not int
        or value['schema_version'] != expected_schema
        or value.get('role') != 'notification_service'
        or value.get('features_disabled') is not True
        or value.get('listen_address') != '127.0.0.1:8084'
    ):
        raise RecoveryRequired('Notification schema/role/disabled readiness failed')
    tables = DELIVERY_TABLES if expected_schema == 5 else TABLES
    counts = value.get('counts')
    if (
        not isinstance(counts, dict)
        or counts.keys() != tables
        or any(type(count) is not int or count < 0 for count in counts.values())
    ):
        raise RecoveryRequired('Notification owning count inventory differs')
    fingerprints = value.get('fingerprints')
    if (
        not isinstance(fingerprints, dict)
        or fingerprints.keys() != tables
        or any(not isinstance(item, str) or not re.fullmatch('[a-f0-9]{32}', item)
               for item in fingerprints.values())
    ):
        raise RecoveryRequired('Notification no-effects evidence incomplete')


def run(effects,release,check,*,clock=time.monotonic,sleep=time.sleep):
    if profiles.version(release)!=3 or effects.request.get("environment")!="s2":raise RecoveryRequired("Notification acceptance is S2-V3 only")
    expected_schema=release.get('versions',{}).get('notification')
    if type(expected_schema) is not int or expected_schema not in SUPPORTED_SCHEMAS:raise RecoveryRequired('Notification release schema is missing or unsupported')
    request=effects.request;client=effects.sides['app'];authority=effects.authority
    def identity():
        view=client.observation();check()
        if view['epoch']!=request['app_epoch']:raise RecoveryRequired('Notification App epoch changed')
        rows=[c for c in view['containers'] if c['workload']=='notification-service']
        if len(rows)!=1 or rows[0]['image']!=release['images']['notification-service']:raise RecoveryRequired('Notification admitted source/image differs')
        return view,rows[0]
    view,before=identity();first=client.notification_snapshot(before['uid']);verify_snapshot(first,expected_schema)
    until=clock()+5
    while clock()<until:check();sleep(min(.25,until-clock()))
    _,current=identity()
    if current['uid']!=before['uid'] or current['container']!=before['container']:raise RecoveryRequired('Notification process changed during observation')
    second=client.notification_snapshot(before['uid']);verify_snapshot(second,expected_schema)
    if first!=second:raise RecoveryRequired('disabled Notification produced a business mutation')
    # Let Kubernetes SIGTERM exercise the unchanged launch guard (1s child grace).
    # Revoking first would SIGKILL the process and cannot prove graceful shutdown.
    client.scale('notification-service',0)
    shutdown_deadline=clock()+10
    while True:
        check();observed=client.observation()
        if observed['epoch']!=request['app_epoch']:raise RecoveryRequired('App restarted during Notification shutdown')
        running=[c for c in observed['containers'] if c['workload']=='notification-service']
        exits=[c for c in observed.get('exited',[]) if c['workload']=='notification-service' and c['uid']==before['uid'] and c['container']==before['container'] and c['finished_at']>0 and c['exit_code']==0]
        if not running and len(exits)==1:break
        if clock()>=shutdown_deadline:raise RecoveryRequired('Notification clean bounded shutdown unproven')
        sleep(.25)
    authority.close_workload(request,'notification-service')
    check();authority.admit(request,'notification-service');client.replace_images('notification-service',release['images'],release['environments']['s2']['configmaps'])
    effects.wait_ready('app',release,check)
    _,after=identity();last=client.notification_snapshot(after['uid']);verify_snapshot(last,expected_schema)
    if last!=first:raise RecoveryRequired('Notification restart mutated owning state')
    return {'schema':last['schema_version'],'image':release['images']['notification-service'],'source':release['source'],'no_effects':'passed','bounded_shutdown':'passed','recovery':'passed'}
