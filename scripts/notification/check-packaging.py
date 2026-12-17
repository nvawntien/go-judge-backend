#!/usr/bin/env python3
"""Offline static package contract and deterministic executable check. No Docker/database invocation."""
import hashlib,os,re,subprocess,tempfile
from pathlib import Path
import yaml
ROOT=Path(__file__).resolve().parents[2]
def check():
    docker=(ROOT/'services/notification/Dockerfile').read_text()
    assert re.search(r'FROM golang:1\.25\.8-alpine@sha256:[0-9a-f]{64} AS builder',docker)
    assert 'FROM scratch' in docker and 'USER 65532:65532' in docker
    assert 'COPY --from=builder /out/ /app/' in docker and 'go mod download' in docker
    assert 'ca-certificates.crt' in docker and 'ENTRYPOINT ["/app/notification"]' in docker
    assert all(x in docker for x in ['-trimpath','-buildvcs=false','-buildid=','SOURCE_DATE_EPOCH','org.opencontainers.image.revision'])
    path=ROOT/'infra/kubernetes/overlays/staging/notification.yaml'
    obj=next(o for o in yaml.safe_load_all(path.read_text()) if o['kind']=='Deployment');pod=obj['spec']['template']['spec'];c=pod['containers'][0]
    assert obj['spec']['replicas']==0 and pod['affinity']['nodeAffinity']['requiredDuringSchedulingIgnoredDuringExecution']['nodeSelectorTerms'][0]['matchExpressions'][0]['values']==['app']
    assert not pod['automountServiceAccountToken'] and c['securityContext']['readOnlyRootFilesystem']
    assert c['resources']['limits']=={'cpu':'1','memory':'512Mi'}
    assert c['command']==['/platform/launch-guard']
    assert len(c['env'])==2 and c['env'][0]['name']=='NOTIFICATION_DATABASE_URL' and 'secretKeyRef' in c['env'][0]['valueFrom']
    assert all(c[k]['exec']['command']==['/app/healthcheck'] for k in ['readinessProbe','livenessProbe','startupProbe'])
    assert not c.get('ports') and pod['terminationGracePeriodSeconds']==10
    outputs={};env=dict(os.environ,GOTOOLCHAIN='go1.25.8',CGO_ENABLED='0',GOOS='linux',GOARCH='amd64')
    with tempfile.TemporaryDirectory(prefix='notification-package-') as tmp:
        for command in ['server','healthcheck']:
            hashes=[]
            for n in range(2):
                output=Path(tmp)/(command+str(n))
                subprocess.run(['go','build','-trimpath','-buildvcs=false','-ldflags=-s -w -buildid=','-o',str(output),'./cmd/'+command],cwd=ROOT/'services/notification',env=env,check=True)
                hashes.append(hashlib.sha256(output.read_bytes()).hexdigest())
            assert hashes[0]==hashes[1],'binary build differs';outputs[command]=hashes[0]
    print('PASS offline package/static safety and repeated linux/amd64 executable equality:',outputs)
    print('NOT EXECUTED: OCI image build, release registration, managed role provisioning, staging smoke')
if __name__=='__main__':check()
