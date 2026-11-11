#!/usr/bin/env python3
"""Create-only etl7 Filesystem mapping probe; no population success authority."""
import argparse
import json
import re
import subprocess
from pathlib import Path

BASE = ['oc', '--context', 'etl7', '--request-timeout=30s', '-n', 'bootc-volume-upload']


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name', required=True)
    parser.add_argument('--values', type=Path, required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--planning', action='store_true')
    parser.add_argument('--measure', action='store_true')
    args = parser.parse_args()
    if args.measure:
        args.planning = True
    if not re.fullmatch(r'story15-probe-[a-z0-9-]{1,32}', args.name):
        raise ValueError('fresh scoped probe name required')
    values = json.loads(args.values.read_text())
    image = values['worker']['applianceImage']
    if not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}', image):
        raise ValueError('pinned Quay appliance required')
    if args.planning:
        for pin in (values['worker']['builderImage'], values['fixture']['image']):
            if not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}', pin):
                raise ValueError('pinned Quay builder and source required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    labels = {'bootc-volume-populator.redhat-cop.com/story15': args.name}
    def meta(name):
        return dict(name=name, namespace='bootc-volume-upload', labels=labels)
    guest = '''import json, subprocess, os
try:
 subprocess.run(['udevadm','settle','--timeout=30'],check=True)
 disks=json.loads(subprocess.check_output(['lsblk','--json','--bytes','--output','NAME,SERIAL,SIZE,TYPE']))['blockdevices']
 out=[d for d in disks if d.get('serial')=='story15-output']
 if len(out)!=1 or out[0]['type']!='disk':raise ValueError('output identity')
 with open('/dev/console','w') as f:f.write('STORY15_MAPPING '+json.dumps({'guestBytes':out[0]['size'],'serial':out[0]['serial']})+'\\n')
finally:
 subprocess.run(['systemctl','poweroff'])
'''
    cloud = dict(ssh_pwauth=False, disable_root=True, users=[], bootcmd=[['systemctl','mask','--now','serial-getty@ttyS0.service']], write_files=[dict(path='/run/story15-probe.py', permissions='0600', content=guest)], runcmd=[['python3','/run/story15-probe.py']])
    pvc = dict(apiVersion='v1',kind='PersistentVolumeClaim',metadata=meta(args.name+'-output'),spec=dict(accessModes=['ReadWriteOnce'],volumeMode='Filesystem',storageClassName='ontap-nas',resources=dict(requests=dict(storage='20Gi'))))
    secret = dict(apiVersion='v1',kind='Secret',type='Opaque',immutable=True,metadata=meta(args.name+'-cloudinit'),stringData=dict(userdata='#cloud-config\n'+json.dumps(cloud)))
    vm = dict(apiVersion='kubevirt.io/v1',kind='VirtualMachine',metadata=meta(args.name),spec=dict(runStrategy='Once',template=dict(metadata=dict(labels=labels),spec=dict(terminationGracePeriodSeconds=60,domain=dict(cpu=dict(cores=4),memory=dict(guest='8Gi'),resources=dict(requests=dict(cpu='2',memory='8Gi'),limits=dict(memory='16Gi')),devices=dict(autoattachPodInterface=False,autoattachSerialConsole=True,logSerialConsole=True,disks=[dict(name='root',disk=dict(bus='virtio'),bootOrder=1),dict(name='cloudinit',disk=dict(bus='virtio')),dict(name='output',disk=dict(bus='virtio'),serial='story15-output')])),volumes=[dict(name='root',containerDisk=dict(image=image)),dict(name='cloudinit',cloudInitNoCloud=dict(secretRef=dict(name=args.name+'-cloudinit'))),dict(name='output',persistentVolumeClaim=dict(claimName=args.name+'-output'))]))))
    objects = [pvc, secret, vm]
    if args.planning:
        pvc['spec'].update(volumeMode='Block', storageClassName='ontap-san')
        scratch = json.loads(json.dumps(pvc))
        scratch['metadata']['name'] = args.name + '-scratch'
        scratch['spec']['resources']['requests']['storage'] = '40Gi'
        cfg = dict(sourceDigest=values['fixture']['image'], builderImage=values['worker']['builderImage'],
                   scratchSerial='story15-scratch', outputSerial='story15-output',
                   artifactBytes=10737418240, credentialMode='default', credentialType='kubernetes.io/dockercfg')
        payload = Path(__file__).resolve().parents[3] / 'internal/worker/payload'
        cloud['write_files'] = [dict(path='/etc/bootc/config.json', permissions='0600', content=json.dumps(cfg))]
        for file in payload.glob('*.py'):
            cloud['write_files'].append(dict(path='/var/lib/bootc-worker/' + file.name, permissions='0600', content=file.read_text()))
        cloud['write_files'].append(dict(path='/var/lib/bootc-worker/guest-plan.py', permissions='0600', content=Path(__file__).with_name('guest-plan.py').read_text()))
        unit = '[Service]\nType=oneshot\nExecStart=/usr/bin/python3 /var/lib/bootc-worker/guest-plan.py\nTimeoutStartSec=3600\nKillMode=control-group\nStandardOutput=null\nStandardError=null\nExecStopPost=/usr/bin/systemctl poweroff\n'
        cloud['write_files'].append(dict(path='/etc/systemd/system/story15-probe.service',permissions='0600',content=unit))
        cloud['runcmd'] = [['systemctl','daemon-reload'], ['systemctl','start','--no-block','story15-probe.service']]
        secret['stringData']['userdata'] = '#cloud-config\n' + json.dumps(cloud)
        spec = vm['spec']['template']['spec']
        spec['networks'] = [dict(name='default',pod={})]
        devices = spec['domain']['devices']
        devices.update(autoattachPodInterface=True, interfaces=[dict(name='default',masquerade={})], filesystems=[dict(name='credentials',virtiofs={})])
        devices['disks'].append(dict(name='scratch',disk=dict(bus='virtio'),serial='story15-scratch'))
        spec['volumes'].extend([dict(name='scratch',persistentVolumeClaim=dict(claimName=args.name+'-scratch')),dict(name='credentials',secret=dict(secretName='story14-default-legacy-auth'))])
        objects.insert(0, scratch)
        if args.measure:
            pvc['spec'].update(volumeMode='Filesystem',storageClassName='ontap-nas')
            cfg['outputBytes'] = 21474443264  # measured by the preceding exact-pins mapping probe
            cloud['write_files'][0]['content'] = json.dumps(cfg)
            for file in cloud['write_files']:
                if file['path'].endswith('/convert.py'):
                    file['content'] = file['content'].replace('21474836480', "CFG['outputBytes']")
                if file['path'].endswith('/guest-plan.py'):
                    file['path'] = '/var/lib/bootc-worker/guest-measure.py'
                    file['content'] = Path(__file__).with_name('guest-measure.py').read_text()
                if file['path'].endswith('.service'):
                    file['content'] = file['content'].replace('guest-plan.py', 'guest-measure.py')
            secret['stringData']['userdata'] = '#cloud-config\n' + json.dumps(cloud)
            vm['metadata']['annotations'] = {'bootc-volume-populator.redhat-cop.com/story15-probe-mode': 'measure'}
    for obj in objects:
        result=subprocess.run(BASE+['create','-f','-','-o','json'],input=json.dumps(obj).encode(),capture_output=True,timeout=40)
        (args.evidence/(obj['kind']+'-create-exit.txt')).write_text(str(result.returncode)+'\n')
        if result.returncode:
            raise RuntimeError('probe creation failed; retain named resources and inspect safe events')
        (args.evidence/(obj['kind']+'-'+obj['metadata']['name']+'.json')).write_bytes(result.stdout)
        (args.evidence/(obj['kind']+'.json')).write_bytes(result.stdout)
        print(obj['kind']+'/'+obj['metadata']['name'])


if __name__=='__main__':
    main()
