#!/usr/bin/env python3
"""Fresh isolated direct-QEMU conversion experiment; no provider acceptance claim."""
import argparse
import base64
import hashlib
import json
import re
from pathlib import Path
import subprocess
import uuid

ROOT = Path(__file__).resolve().parents[3]
NS = 'bootc-volume-upload'
IMAGE = 'quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:98e83c5458fa3c1e59af4d0989448fd13aefe6df4a43e885aa6875019d6c2123'
SOURCE = 'quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606'
BUILDER = 'quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c'


def create(obj, directory):
    kind = obj['kind']
    name = obj['metadata']['name']
    path = directory / (kind + '-' + name + '.json')
    path.write_text(json.dumps(obj, indent=2))
    result = subprocess.run(['kubectl', '--context', 'etl7', '--request-timeout=20s', 'create', '-f', str(path), '-o', 'json'], capture_output=True, check=True,timeout=30)
    (directory / (kind + '-' + name + '-created.json')).write_bytes(result.stdout)
    return json.loads(result.stdout)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--evidence', required=True, type=Path)
    parser.add_argument('--image', default=IMAGE)
    parser.add_argument('--source', default=SOURCE)
    parser.add_argument('--credential-secret')
    parser.add_argument('--filesystem', action='store_true')
    parser.add_argument('--start-gated', action='store_true', help='Harness-only scheduling gate for pre-use credential rotation')
    parser.add_argument('--runtime-sha256', help='Use packaged Go runtime with immutable data-only config')
    parser.add_argument('--verifier-image')
    parser.add_argument('--deadline-seconds',type=int,default=6600)
    parser.add_argument('--log-level', choices=['info', 'debug'], default='info')
    parser.add_argument('--output-gib',type=int,default=20)
    parser.add_argument('--scratch-gib',type=int,default=40)
    args = parser.parse_args()
    if any(not re.fullmatch(r'[a-z0-9./_-]+@sha256:[a-f0-9]{64}', value) for value in (args.image, args.source)):
        raise ValueError('digest-pinned images required')
    if not 1 <= args.deadline_seconds <= 7200 or not 1 <= args.output_gib <= 80 or not 1 <= args.scratch_gib <= 80:
        raise ValueError('bounded probe resources required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    run = 'story113-probe-' + uuid.uuid4().hex[:8]
    invocation = str(uuid.uuid4())
    payload = ROOT / 'internal/worker/payload'
    digest = hashlib.sha256()
    files = []
    for path in sorted(payload.glob('*.py')):
        data = path.read_bytes()
        digest.update(path.name.encode() + b'\0' + data + b'\0')
        files.append({'path': '/var/lib/bootc-worker/' + path.name, 'permissions': '0644', 'content': data.decode()})
    config = {'invocationId': invocation, 'requestUid': str(uuid.uuid4()), 'attemptSequence': 1,
              'sourceDigest': args.source, 'payloadSHA256': digest.hexdigest(), 'artifactBytes': 0,
              'deadlineSeconds': args.deadline_seconds, 'builderImage': BUILDER, 'scratchSerial': 'scratch-probe',
              'outputSerial': 'output-probe', 'credentialMode': 'anonymous', 'credentialType': '',
              'storageVersion': 2, 'requestedBytes': args.output_gib*1024**3, 'outputBytes': 0, 'scratchBytes': args.scratch_gib*1024**3}
    if args.credential_secret:
        config['credentialMode'] = 'default'
        config['credentialType'] = subprocess.check_output(['kubectl','--context','etl7','-n',NS,'get','secret',args.credential_secret,'-o','jsonpath={.type}'],text=True)
        if config['credentialType'] not in ('kubernetes.io/dockerconfigjson','kubernetes.io/dockercfg'):
            raise ValueError('unsupported credential type')
    if args.runtime_sha256:
        if not re.fullmatch(r'[a-f0-9]{64}', args.runtime_sha256) or not args.verifier_image or not re.fullmatch(r'[a-z0-9./_-]+@sha256:[a-f0-9]{64}',args.verifier_image):
            raise ValueError('Go runtime binary hash and pinned verifier required')
        config={k:config[k] for k in ('invocationId','requestUid','attemptSequence','sourceDigest','builderImage','requestedBytes','scratchBytes','deadlineSeconds','credentialMode','credentialType')}
        config.update(schemaVersion=4,workerUid='',runtimeSHA256=args.runtime_sha256,outputMode='Filesystem' if args.filesystem else 'Block',logLevel=args.log_level)
    (args.evidence / 'config.json').write_text(json.dumps(config, indent=2))
    files.append({'path': '/etc/bootc/config.json', 'permissions': '0600', 'content': json.dumps(config)})
    unit = '[Unit]\nAfter=network-online.target\nWants=network-online.target\n[Service]\nType=oneshot\nExecStart=/usr/bin/python3 /var/lib/bootc-worker/supervisor.py\nTimeoutStartSec=6690\nTimeoutStopSec=30\nKillMode=control-group\nStandardOutput=null\nStandardError=null\nExecStopPost=/usr/bin/systemctl poweroff\n'
    files.append({'path': '/etc/systemd/system/bootc-converter.service', 'permissions': '0644', 'content': unit})
    cloud = {'ssh_pwauth': False, 'disable_root': True, 'users': [], 'bootcmd': [['systemctl','mask','--now','serial-getty@ttyS0.service']], 'write_files':files, 'runcmd': [['systemctl','daemon-reload'], ['systemctl','start','--no-block','bootc-converter.service']]}
    (args.evidence/'user-data').write_text('#cloud-config\n'+json.dumps(cloud))
    (args.evidence/'meta-data').write_text('instance-id: '+invocation+'\nlocal-hostname: bootc-probe\n')
    (args.evidence/'network-config').write_text('version: 2\nethernets:\n  probe:\n    match:\n      macaddress: "52:54:00:12:34:56"\n    dhcp4: true\n')
    subprocess.run(['genisoimage','-quiet','-output',str(args.evidence/'seed.iso'),'-volid','cidata','-joliet','-rock',str(args.evidence/'user-data'),str(args.evidence/'meta-data'),str(args.evidence/'network-config')],check=True)
    def meta(name):
        return {'name':name,'namespace':NS,'labels':{'story113-probe':run}}
    create({'apiVersion':'v1','kind':'ServiceAccount','metadata':meta(run),'automountServiceAccountToken':False},args.evidence)
    cm={'apiVersion':'v1','kind':'ConfigMap','metadata':meta(run),'immutable':True}
    if args.runtime_sha256:
        cm['data']={'request.json':json.dumps(config)}
    else:
        cm.update(binaryData={'seed.iso':base64.b64encode((args.evidence/'seed.iso').read_bytes()).decode()},data={'launch.sh':(ROOT/'test/prototype/story113/launch-probe.sh').read_text()})
    create(cm,args.evidence)
    for volume,size in [('scratch',str(args.scratch_gib)+'Gi'),('output',str(args.output_gib)+'Gi')]:
        create({'apiVersion':'v1','kind':'PersistentVolumeClaim','metadata':meta(run+'-'+volume),'spec':{'accessModes':['ReadWriteOnce'],'volumeMode':'Filesystem' if args.filesystem and volume == 'output' else 'Block','storageClassName':'ontap-nas' if args.filesystem and volume == 'output' else 'ontap-san','resources':{'requests':{'storage':size}}}},args.evidence)
    pod={'apiVersion':'v1','kind':'Pod','spec':{
        'restartPolicy':'Never','automountServiceAccountToken':False,'terminationGracePeriodSeconds':40,
        'securityContext':{'runAsNonRoot':True,'seccompProfile':{'type':'RuntimeDefault'}},
        'nodeSelector':{'kubernetes.io/hostname':'dl380g9-8.etl7.ocp.rht-labs.com'},
        'containers':[{'name':'appliance','command':['/bin/bash','/seed/launch.sh'],
            'securityContext':{'allowPrivilegeEscalation':False,'readOnlyRootFilesystem':True,'capabilities':{'drop':['ALL']}},
            'volumeMounts':[{'name':'work','mountPath':'/work'},{'name':'seed','mountPath':'/seed','readOnly':True}],
            'resources':{'requests':{'cpu':'1','memory':'9Gi','ephemeral-storage':'16Gi','devices.kubevirt.io/kvm':'1'},
                         'limits':{'cpu':'2','memory':'12Gi','ephemeral-storage':'24Gi','devices.kubevirt.io/kvm':'1'}}}]}}
    pod['metadata']=meta(run)
    pod['metadata']['annotations']={'openshift.io/required-scc':'restricted-v2'}
    spec=pod['spec'];spec['serviceAccountName']=run;spec['activeDeadlineSeconds']=7500
    spec['volumes']=[{'name':'work','emptyDir':{'sizeLimit':'20Gi'}},{'name':'seed','configMap':{'name':run,'defaultMode':292}}]+[{'name':v,'persistentVolumeClaim':{'claimName':run+'-'+v}} for v in ['scratch','output']]
    container=spec['containers'][0];container['image']=args.image;container.pop('env',None)
    container['volumeDevices']=[{'name':v,'devicePath':'/dev/bootc-'+v} for v in ['scratch','output']]
    container['resources']['requests']['memory']='9Gi';container['resources']['limits']['memory']='12Gi'
    if args.filesystem:
        container['volumeDevices'] = [v for v in container['volumeDevices'] if v['name'] != 'output']
        container['volumeMounts'].append({'name':'output','mountPath':'/output'})
    if args.credential_secret:
        key='.dockerconfigjson' if config['credentialType']=='kubernetes.io/dockerconfigjson' else '.dockercfg'
        spec['volumes'].append({'name':'credentials','secret':{'secretName':args.credential_secret,'defaultMode':288,'items':[{'key':key,'path':key}]}})
        container['volumeMounts'].append({'name':'credentials','mountPath':'/credentials','readOnly':True})
    if args.runtime_sha256:
        container.pop('command')
        container['env']=[{'name':'POD_UID','valueFrom':{'fieldRef':{'apiVersion':'v1','fieldPath':'metadata.uid'}}}]
        container['volumeMounts'][1]['mountPath']='/config'
    if args.start_gated:
        spec['schedulingGates']=[{'name':'bootc-volume-populator.redhat-cop.com/probe-ready'}]
    observed=create(pod,args.evidence)
    (args.evidence/'run.json').write_text(json.dumps({'name':run,'uid':observed['metadata']['uid'],'scope':'packaged Go feasibility' if args.runtime_sha256 else 'legacy Python transport feasibility','config':config,'verifierImage':args.verifier_image},indent=2))
    print(run)


if __name__ == '__main__':
    main()
