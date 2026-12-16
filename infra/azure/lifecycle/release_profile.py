"""Explicit release inventories; historical media identities never acquire new owners."""
BASE_APPS=frozenset({'website','auth-service','problem-service','submission-service','judge-worker','go-judge'})
BASE_APP=frozenset({'website','auth-service','problem-service','submission-service','envoy'})
BASE_OWNERS=('auth','problem','submission')
BASE_CHECKS=frozenset({'go','postgres-integration','frontend','edge','compose','deployment-scripts','judge-benchmark','images','openspec'})
MONITORING=frozenset({'alloy','victorialogs','prometheus','grafana'})
NOTIFICATION='notification-service'
FORMATS=tuple('application/vnd.astracode.release.v'+str(n)+'+json' for n in (1,2,3,4,5,6,7,8,9,10,11,12,13,14))
def version(value):
    if isinstance(value,dict) and 'release_format' in value:
        try:return FORMATS.index(value['release_format'])+1
        except ValueError:raise ValueError('unsupported release media type') from None
    number=value.get('contract_version',1) if isinstance(value,dict) else value
    if type(number) is not int or number not in (1,2,3,4,5,6,7,8,9,10,11,12,13,14):raise ValueError('unsupported release contract version')
    return number
def owners(value):return BASE_OWNERS+(('notification',) if version(value)>=3 else ())+(('contest',) if version(value)>=4 else ())+(('learning',) if version(value)>=5 else ())+(('discussion',) if version(value)>=9 else ())+(('analytics',) if version(value)>=13 else ())
def applications(value):return BASE_APPS|({'analytics-service'} if version(value)>=13 else set())|({'discussion-service'} if version(value)>=9 else set())|({'learning-service'} if version(value)>=5 else set())|({'contest-service'} if version(value)>=4 else set())|({NOTIFICATION} if version(value)>=3 else set())
def images(value):return applications(value)|{'envoy','postgres','redis','kafka','kafka-init','minio','migrate'}|(MONITORING if version(value)>=2 else set())
def app_workloads(value,slot):
    if slot not in ('s2','s3'):raise ValueError('unknown release slot')
    return BASE_APP|({'analytics-service'} if version(value)>=13 and slot=='s2' else set())|({'discussion-service'} if version(value)>=9 and slot=='s2' else set())|({'learning-service'} if version(value)>=5 and slot=='s2' else set())|({'contest-service'} if version(value)>=4 and slot=='s2' else set())|({NOTIFICATION} if version(value)>=3 and slot=='s2' else set())
def workloads(value,slot):return app_workloads(value,slot)|{'judge-worker','go-judge','migrate'}|(MONITORING if version(value)>=2 else set())
def checks(value):return BASE_CHECKS|({'notification-contracts'} if version(value)>=3 else set())
def artifact(value):return FORMATS[version(value)-1]
def monitoring(media):return media in FORMATS[1:]
def app_order(value,slot):
    return tuple(n for n in ('auth-service','problem-service','submission-service','website','envoy','notification-service','contest-service','learning-service','discussion-service','analytics-service') if n in app_workloads(value,slot))
