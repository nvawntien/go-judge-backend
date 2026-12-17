"""Capture owned native failure evidence before the owner destroys its nodes."""
import json,re,time
from pathlib import Path

def capture(cluster,output):
    output=Path(output)/('diagnostics-'+str(time.time_ns()));output.mkdir(parents=True)
    failures=[]
    for name,args in [('pods',['get','pods','-A','-o','json']),('events',['get','events','-A','-o','json']),('deployments',['get','deployments','-A','-o','json']),('replicasets',['get','replicasets','-A','-o','json']),('nodes',['get','nodes','-o','json']),('operator-routes',['get','ingressroutes.traefik.io','-A','-o','json']),('services',['get','services','-A','-o','json']),('endpoint-slices',['get','endpointslices.discovery.k8s.io','-A','-o','json'])]:
        try:(output/(name+'.json')).write_text(cluster.kubectl(*args)+'\n')
        except Exception as error:failures.append(dict(probe=name,error_type=type(error).__name__))
    for role in cluster.nodes:
        for name,args in [('cri',['/bin/crictl','ps','-a','-o','json']),('nft',['nft','-j','list','ruleset']),('mounts',['findmnt','--json']),('disk',['df','-B1'])]:
            try:(output/(role+'-'+name+'.json' if name!='disk' else role+'-disk.txt')).write_text(cluster.exec(role,*args)+'\n')
            except Exception as error:failures.append(dict(probe=role+'-'+name,error_type=type(error).__name__))
    for name in ['alloy','victorialogs','prometheus','grafana']:
        try:(output/(name+'-tail.txt')).write_text(cluster.kubectl('-n','astracode-app','logs','deployment/'+name,'--all-containers','--tail=100')+'\n')
        except Exception as error:failures.append(dict(probe=name+'-logs',error_type=type(error).__name__))
    # A restarted container's current logs cannot explain its previous exit.
    # Restrict the extra read to named monitoring containers and the owned
    # namespace; never enumerate Secrets or arbitrary application workloads.
    try:
        pods=json.loads((output/'pods.json').read_text())['items']
        for pod in pods:
            metadata=pod['metadata'];name=metadata['name']
            if metadata['namespace']!='astracode-app' or not re.fullmatch(r'[a-z0-9]([-a-z0-9]*[a-z0-9])?',name):continue
            for container in pod.get('status',{}).get('containerStatuses',[]):
                component=container.get('name')
                if component not in ('alloy','victorialogs','prometheus','grafana') or container.get('restartCount',0)<1:continue
                probe='previous-'+name+'-'+component
                try:
                    previous=cluster.kubectl('-n','astracode-app','logs','pod/'+name,'-c',component,'--previous','--tail=100')
                    # Kubelet can return this error text with a successful CLI
                    # exit; it is missing evidence, never a previous log.
                    if previous.strip().startswith('unable to retrieve container logs for containerd://'):
                        raise RuntimeError('Previous container log unavailable')
                    (output/(probe+'.txt')).write_text(previous+'\n')
                except Exception as error:failures.append(dict(probe=probe,error_type=type(error).__name__))
    except Exception as error:failures.append(dict(probe='previous-logs-inventory',error_type=type(error).__name__))
    try:(output/'traefik-tail.txt').write_text(cluster.kubectl('-n','kube-system','logs','deployment/traefik','--all-containers','--tail=200')+'\n')
    except Exception as error:failures.append(dict(probe='traefik-logs',error_type=type(error).__name__))
    (output/'capture.json').write_text(json.dumps(dict(failures=failures),indent=2)+'\n')
    return output
