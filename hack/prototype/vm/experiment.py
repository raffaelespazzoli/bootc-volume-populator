#!/usr/bin/env python3
"""Create-only, explicit-context disposable VM converter experiment."""
import argparse
import base64
import json
import re
import shlex
import subprocess
import sys
import time
import uuid
from pathlib import Path

import yaml

HERE = Path(__file__).resolve().parent
NAMESPACE = 'bootc-volume-upload'
LABEL = 'bootc-volume-populator.redhat-cop.com/vm-run'
GUEST = 'quay.io/containerdisks/fedora@sha256:1217dcc8c58dbc3ca08e0323929b86f609506121adb01d0fd892232f2c0544f6'
LOG_LIMIT = 1048576
MAX_CONSOLE_BYTES = 64 * LOG_LIMIT
CREATE_TOKEN = LABEL + "-create-token"


def validate(args):
    if args.context != 'etl7':
        raise ValueError('explicit --context etl7 required')
    for image, repo in [(args.source, 'test'), (args.worker, 'worker')]:
        if not re.fullmatch(r'quay\.io/raffaelespazzoli/bootc-volume-upload-' + repo + r'@sha256:[a-f0-9]{64}', image):
            raise ValueError('public experiment repository digest pin required')
    if str(uuid.UUID(args.run_id)) != args.run_id:
        raise ValueError('canonical run UUID required')
    if not 300 <= args.build_seconds <= 7200:
        raise ValueError('build bound must be 300..7200 seconds')


def manifests(args):
    validate(args)
    name = 'converter-vm-' + args.run_id[:8]
    labels = {LABEL: args.run_id}
    env = dict(RUN_ID=args.run_id, SOURCE_IMAGE=args.source, WORKER_IMAGE=args.worker,
               SCRATCH_SERIAL='scratch-' + args.run_id[:8], OUTPUT_SERIAL='output-' + args.run_id[:8],
               BUILD_SECONDS=str(args.build_seconds),
               TEST_FAULT_AFTER_PARTIAL_COPY='1' if getattr(args, 'test_fault_after_partial_copy', False) else '0')
    files = [('guest-convert.sh', '/usr/local/bin/guest-convert.sh', '0755'),
             ('guest-supervisor.sh', '/usr/local/bin/guest-supervisor.sh', '0755'),
             ('disk-guard.py', '/usr/local/lib/bootc/disk-guard.py', '0644'),
             ('../verify-disk.py', '/usr/local/lib/bootc/verify-disk.py', '0644')]
    cloud = dict(ssh_pwauth=False, disable_root=True, users=[],
                 write_files=[dict(path=target, permissions=mode, content=(HERE / src).read_text())
                              for src, target, mode in files])
    cloud['write_files'].append(dict(path='/etc/bootc-experiment.env', permissions='0600',
                                    content=''.join('export ' + k + '=' + shlex.quote(v) + '\n' for k, v in env.items())))
    cloud['bootcmd'] = [['systemctl', 'mask', '--now', 'serial-getty@ttyS0.service']]
    unit = (HERE / 'bootc-converter.service').read_text().replace('@RUNTIME_SECONDS@', str(args.build_seconds + 90))
    cloud['write_files'].append(dict(path='/etc/systemd/system/bootc-converter.service', permissions='0644', content=unit))
    cloud['runcmd'] = [['systemctl', 'daemon-reload'],
                       ['systemctl', 'start', '--no-block', 'bootc-converter.service']]
    disks = [dict(name=n, disk=dict(bus='virtio'), **({'serial': env[n.upper() + '_SERIAL']} if n in ('scratch', 'output') else {}))
             for n in ('root', 'cloudinit', 'scratch', 'output')]
    volumes = [dict(name='root', containerDisk=dict(image=GUEST)),
               dict(name='cloudinit', cloudInitNoCloud=dict(secretRef=dict(name=name + '-cloudinit'))),
               *[dict(name=n, persistentVolumeClaim=dict(claimName=name + '-' + n)) for n in ('scratch', 'output')]]
    vm = dict(apiVersion='kubevirt.io/v1', kind='VirtualMachine', metadata=dict(name=name, namespace=NAMESPACE, labels=labels),
              spec=dict(runStrategy='Once', template=dict(metadata=dict(labels=labels), spec=dict(
                  terminationGracePeriodSeconds=60,
                  domain=dict(cpu=dict(cores=4), memory=dict(guest='8Gi'),
                              resources=dict(requests=dict(cpu='2', memory='8Gi'), limits=dict(memory='16Gi')),
                              devices=dict(logSerialConsole=True, autoattachSerialConsole=True,
                                           autoattachPodInterface=True, disks=disks,
                                           interfaces=[dict(name='default', masquerade={})])),
                  networks=[dict(name='default', pod={})], volumes=volumes))))
    claims = [dict(apiVersion='v1', kind='PersistentVolumeClaim', metadata=dict(name=name + '-' + n, namespace=NAMESPACE, labels=labels),
                   spec=dict(accessModes=['ReadWriteOnce'], volumeMode='Block', storageClassName='ontap-san',
                             resources=dict(requests=dict(storage=size))))
              for n, size in [('scratch', '40Gi'), ('output', '20Gi')]]
    secret = dict(apiVersion='v1', kind='Secret', type='Opaque', immutable=True,
                  metadata=dict(name=name + '-cloudinit', namespace=NAMESPACE, labels=labels),
                  data=dict(userdata=base64.b64encode(('#cloud-config\n' + yaml.safe_dump(cloud)).encode()).decode()))
    return [*claims, secret, vm]


def contains(actual, expected):
    """Reject admission changes to submitted constraints while permitting defaults."""
    if isinstance(expected, dict):
        return isinstance(actual, dict) and all(k in actual and contains(actual[k], v) for k, v in expected.items())
    if isinstance(expected, list):
        return isinstance(actual, list) and len(actual) == len(expected) and all(contains(a, e) for a, e in zip(actual, expected))
    return actual == expected


def validate_vm_security(vm):
    spec = vm['spec']['template']['spec']
    if 'cpu' in spec['domain']['resources'].get('limits', {}):
        raise ValueError('admission added a CPU limit')
    if spec.get('hostNetwork') or spec.get('hostPID') or spec.get('hostIPC'):
        raise ValueError('host namespace requested')
    if any('hostDisk' in v or 'serviceAccount' in v for v in spec['volumes']):
        raise ValueError('host disk or guest API token volume requested')


def validate_platform(version, storage, virtualization, nodes):
    desired = version.get('status', {}).get('desired', {}).get('version', '')
    history = version.get('status', {}).get('history', [])
    if not desired.startswith('4.22.') or not history or history[0].get('state') != 'Completed' or history[0].get('version') != desired:
        raise ValueError('completed OpenShift 4.22 rollout required')
    versions = [v.get('version', '') for h in virtualization.get('items', [])
                for v in h.get('status', {}).get('versions', []) if v.get('name') == 'operator']
    if not versions or any(not v.startswith('4.22.') for v in versions):
        raise ValueError('Virtualization 4.22 required')
    if storage.get('provisioner') != 'csi.trident.netapp.io':
        raise ValueError('ontap-san must use Trident CSI')
    if not any(n.get('status', {}).get('nodeInfo', {}).get('architecture') == 'amd64' for n in nodes.get('items', [])):
        raise ValueError('amd64 node required')


def validate_runtime(vm, vmi, pod=None):
    """Enforce the observed non-root KubeVirt profile, not guest privileges."""
    spec = vmi['spec']
    if not contains(spec, vm['spec']['template']['spec']):
        raise ValueError('instantiated VMI changed submitted constraints')
    validate_vm_security({'spec': {'template': {'spec': spec}}})
    devices = spec['domain']['devices']
    if devices.get('hostDevices') or devices.get('gpus') or devices.get('filesystems'):
        raise ValueError('unapproved guest device attachment')
    if pod is None:
        return
    if (pod['metadata'].get('labels', {}).get('kubevirt.io/created-by') != vmi['metadata']['uid'] or
            not any(o.get('uid') == vmi['metadata']['uid'] for o in pod['metadata'].get('ownerReferences', []))):
        raise ValueError('launcher ownership mismatch')
    ps = pod['spec']
    if pod['metadata'].get('annotations', {}).get('openshift.io/scc') != 'kubevirt-controller':
        raise ValueError('unapproved launcher SCC')
    if (ps.get('automountServiceAccountToken') is not False or
            any(ps.get(k) for k in ('hostNetwork', 'hostPID', 'hostIPC', 'shareProcessNamespace')) or
            ps.get('ephemeralContainers')):
        raise ValueError('launcher token, host namespace or extra debug container forbidden')
    if any(set(v) - {'name', 'emptyDir', 'secret', 'persistentVolumeClaim'} for v in ps.get('volumes', [])):
        raise ValueError('unapproved launcher volume type')
    expected_claims = {v['persistentVolumeClaim']['claimName'] for v in spec['volumes'] if 'persistentVolumeClaim' in v}
    expected_secrets = {v['cloudInitNoCloud']['secretRef']['name'] for v in spec['volumes'] if 'cloudInitNoCloud' in v}
    actual_claims = {v['persistentVolumeClaim']['claimName'] for v in ps.get('volumes', []) if 'persistentVolumeClaim' in v}
    actual_secrets = {v['secret']['secretName'] for v in ps.get('volumes', []) if 'secret' in v}
    if actual_claims != expected_claims or actual_secrets != expected_secrets:
        raise ValueError('launcher attached unapproved claim or secret')
    sc = ps.get('securityContext', {})
    profile = {'type': 'Localhost', 'localhostProfile': 'kubevirt/kubevirt.json'}
    if (sc.get('runAsUser') != 107 or sc.get('runAsNonRoot') is not True or sc.get('seccompProfile') != profile or sc.get('sysctls') or sc.get('seLinuxOptions') or
            sc.get('runAsGroup') != 107 or sc.get('fsGroup') != 107 or sc.get('supplementalGroups')):
        raise ValueError('unapproved launcher pod security profile')
    containers = ps.get('containers', []) + ps.get('initContainers', [])
    names = [c['name'] for c in containers]
    if set(names) != {'compute', 'volumeroot', 'guest-console-log', 'container-disk-binary', 'volumeroot-init'} or len(names) != 5:
        raise ValueError('unexpected launcher containers')
    for c in containers:
        cs = c.get('securityContext', {})
        if (cs.get('privileged', False) or cs.get('allowPrivilegeEscalation') is not False or
                cs.get('runAsUser', sc['runAsUser']) != 107 or cs.get('runAsGroup', sc['runAsGroup']) != 107 or
                cs.get('runAsNonRoot', sc['runAsNonRoot']) is not True or
                cs.get('seccompProfile', profile) != profile or cs.get('procMount', 'Default') != 'Default' or
                cs.get('seLinuxOptions') or cs.get('windowsOptions')):
            raise ValueError('unapproved launcher container security profile')
        caps = cs.get('capabilities', {})
        allowed = {'NET_BIND_SERVICE'} if c['name'] == 'compute' else set()
        if set(caps.get('drop', [])) != {'ALL'} or set(caps.get('add', [])) - allowed:
            raise ValueError('unapproved launcher capabilities')
        # KubeVirt utility sidecars retain their platform CPU limits. The guest
        # conversion compute container must not acquire the removed CPU limit.
        if c['name'] == 'compute' and 'cpu' in c.get('resources', {}).get('limits', {}):
            raise ValueError('admission added a conversion CPU limit')


def clean_console(console):
    # Serial terminal formatting is not part of the record protocol.
    clean = re.sub(r'\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)', '', console)
    clean = re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]', '', clean).replace('\r', '')
    return clean


def result_from_console(console, args):
    clean = clean_console(console)
    records = [json.loads(line[len('BOOTC_VM_RESULT '):]) for line in clean.splitlines()
               if line.startswith('BOOTC_VM_RESULT ')]
    if len(records) != 1:
        raise ValueError('exactly one structured guest result required')
    result = records[0]
    if (result.get('schemaVersion') != 1 or result.get('runId') != args.run_id or
            result.get('source') != args.source or result.get('worker') != args.worker or
            type(result.get('exitCode')) is not int or result['exitCode'] != 0 or
            type(result.get('bytes')) is not int or not 1048576 <= result['bytes'] <= 21474836480 or
            result['bytes'] % 512 or not re.fullmatch(r'[a-f0-9]{64}', result.get('sha256') or '')):
        raise ValueError('failed, invalid or mismatched guest result')
    return result


def fault_from_console(console, args):
    records = [json.loads(line[len('BOOTC_VM_FAULT_READY '):]) for line in clean_console(console).splitlines()
               if line.startswith('BOOTC_VM_FAULT_READY ')]
    if not records:
        return None
    if len(records) != 1:
        raise ValueError('duplicate fault-ready record')
    result = records[0]
    if (result.get('schemaVersion') != 1 or result.get('runId') != args.run_id or
            result.get('source') != args.source or result.get('worker') != args.worker or
            result.get('outputSerial') != 'output-' + args.run_id[:8] or
            type(result.get('writtenBytes')) is not int or result['writtenBytes'] != 64*1024*1024 or
            type(result.get('artifactBytes')) is not int or not result['writtenBytes'] < result['artifactBytes'] <= 21474836480 or
            result['artifactBytes'] % 512 or not re.fullmatch('[a-f0-9]{64}', result.get('sha256') or '') or
            not re.fullmatch('[a-f0-9]{64}', result.get('prefixSha256') or '')):
        raise ValueError('invalid or mismatched fault-ready record')
    return result


def validate_fault_running(vm, vmi, pod, vm_uid, vmi_uid, pod_uid, args, console):
    if (vm['metadata']['uid'] != vm_uid or vm['metadata'].get('labels', {}).get(LABEL) != args.run_id or
            vm['spec'].get('runStrategy') != 'Once' or
            vmi['metadata']['uid'] != vmi_uid or vmi.get('status', {}).get('phase') != 'Running' or
            not any(o['uid'] == vm_uid for o in vmi['metadata'].get('ownerReferences', [])) or
            pod['metadata']['uid'] != pod_uid or pod.get('status', {}).get('phase') != 'Running' or
            pod['metadata'].get('labels', {}).get('kubevirt.io/created-by') != vmi_uid or
            not any(o['uid'] == vmi_uid for o in pod['metadata'].get('ownerReferences', []))):
        raise ValueError('fault interruption requires exact owned running VMI and launcher')
    if any(line.startswith('BOOTC_VM_RESULT ') for line in clean_console(console).splitlines()):
        raise ValueError('guest already emitted completion before interruption')
    if fault_from_console(console, args) is None:
        raise ValueError('fresh fault-ready marker required before halt')


def writers_stopped(vmis, pods, claim_names, vm_uid, vmi_uid, pod_uid):
    """Require terminal/absent recorded workers and no active namespace claim user."""
    terminal = ('Succeeded', 'Failed')
    for obj in [*vmis, *pods]:
        metadata = obj['metadata']
        is_worker = metadata['uid'] in (vmi_uid, pod_uid) or any(
            o['uid'] in (vm_uid, vmi_uid) for o in metadata.get('ownerReferences', []))
        uses_claim = any(v.get('persistentVolumeClaim', {}).get('claimName') in claim_names
                         for v in obj.get('spec', {}).get('volumes', []))
        if (is_worker or uses_claim) and obj.get('status', {}).get('phase') not in terminal:
            return False
    return True


def console_delta(previous, current):
    """Keep progress visible when kubectl's bounded log window advances."""
    if current.startswith(previous):
        return current[len(previous):]
    # A fixed-size suffix keeps comparison bounded even for 1MiB snapshots.
    anchor = previous[-4096:]
    position = current.rfind(anchor) if anchor else -1
    if position >= 0:
        return current[position + len(anchor):]
    # More than one window may arrive between polls. Label the refresh so a
    # repeated tail is not mistaken for uninterrupted, lossless streaming.
    return '\n[serial log window refreshed; showing latest tail]\n' + current[-8192:]


class Run:
    def __init__(self, args, directory):
        self.args, self.directory = args, directory
        self.base = ['kubectl', '--context', args.context, '--request-timeout=20s', '-n', NAMESPACE]
        self.inventory = []
        self.create_token = str(uuid.uuid4())
        self.console_tail = ""
        self.console_bytes = 0
        self.diagnostic_errors = []

    def command(self, *argv, data=None, optional=False):
        cmd = [*self.base, *argv]
        # kubectl's byte-limited serial tail may split a UTF-8 character. Only
        # this diagnostic stream is lossy; API JSON and other commands stay strict.
        console_logs = bool(argv) and argv[0] == 'logs' and any(
            flag in ('-c', '--container') and value == 'guest-console-log'
            for flag, value in zip(argv, argv[1:]))
        completed = subprocess.run(cmd, input=data, text=True, encoding='utf-8',
                                   errors='replace' if console_logs else 'strict',
                                   capture_output=True, timeout=30)
        with (self.directory / 'commands.jsonl').open('a') as stream:
            stream.write(json.dumps(dict(time=time.time(), command=cmd, exitCode=completed.returncode)) + '\n')
        if completed.returncode and not optional:
            raise RuntimeError(completed.stderr[:4000])
        return completed

    def get(self, kind, name):
        return json.loads(self.command('get', kind, name, '-o', 'json').stdout)

    def save(self, name, obj):
        (self.directory / name).write_text(json.dumps(obj, indent=2) + '\n')

    def owned(self, obj, uid):
        if obj['metadata']['uid'] != uid or obj['metadata'].get('labels', {}).get(LABEL) != self.args.run_id:
            raise ValueError('resource UID/experiment ownership changed')

    def diagnostic_error(self, operation, error):
        self.diagnostic_errors.append(dict(operation=operation, errorType=type(error).__name__))
        try:
            self.save('diagnostic-errors.json', self.diagnostic_errors)
        except OSError:
            # Never replace an operational error with an evidence disk failure.
            print('Diagnostic persistence failed', file=sys.stderr)

    def remember_created(self, obj):
        self.inventory.append(dict(kind=obj['kind'], name=obj['metadata']['name'], uid=obj['metadata']['uid']))
        self.save('inventory.json', self.inventory)
        self.save(obj['metadata']['name'] + '-admitted.json', obj)

    def create(self, obj):
        # A fresh unpredictable token identifies this invocation, even if the
        # create response is lost. A matching name/run label alone is not proof.
        obj['metadata'].setdefault('annotations', {})[CREATE_TOKEN] = self.create_token
        existing = self.command('get', obj['kind'], obj['metadata']['name'], '--ignore-not-found', '-o', 'json')
        if existing.stdout.strip():
            raise ValueError('create target already exists; refusing adoption')
        try:
            created = json.loads(self.command('create', '-f', '-', '-o', 'json', data=json.dumps(obj)).stdout)
        except Exception:
            try:
                recovered = self.get(obj['kind'], obj['metadata']['name'])
                metadata = recovered['metadata']
                if (metadata.get('annotations', {}).get(CREATE_TOKEN) != self.create_token or
                        metadata.get('labels', {}).get(LABEL) != self.args.run_id or
                        metadata.get('name') != obj['metadata']['name'] or metadata.get('namespace') != NAMESPACE or
                        recovered.get('kind') != obj['kind'] or not metadata.get('uid')):
                    raise ValueError('ambiguous create ownership not established')
                self.remember_created(recovered)
            except Exception as recovery_error:
                self.diagnostic_error('recover-create:' + obj['kind'], recovery_error)
            raise
        self.remember_created(created)
        self.owned(created, created['metadata']['uid'])
        if created['metadata'].get('annotations', {}).get(CREATE_TOKEN) != self.create_token:
            raise ValueError('create ownership token changed')
        return created

    def record_console(self, current):
        previous = self.console_tail
        gap = False
        if current.startswith(previous):
            delta = current[len(previous):]
            gap = not previous and len(current.encode()) >= LOG_LIMIT
        else:
            anchor = previous[-4096:]
            position = current.rfind(anchor) if anchor else -1
            gap = position < 0
            delta = current if gap else current[position + len(anchor):]
        if gap:
            with (self.directory / 'console-gaps.jsonl').open('a') as stream:
                stream.write(json.dumps(dict(time=time.time(), reason='log window exceeded observed overlap')) + '\n')
            delta = '\n[serial evidence gap: refreshed bounded log window]\n' + delta
        size = len(delta.encode())
        if self.console_bytes + size > MAX_CONSOLE_BYTES:
            raise ValueError('serial evidence size bound exceeded; run stopped')
        with (self.directory / 'console.log').open('a') as stream:
            stream.write(delta)
        self.console_bytes += size
        self.console_tail = current
        print(console_delta(previous, current), end='', flush=True)

    def halt(self, name, uid):
        # Atomic UID test prevents stopping a replacement VM. Never delete storage.
        self.command('patch', 'vm', name, '--type=json', '-p', json.dumps([
            dict(op='test', path='/metadata/uid', value=uid),
            dict(op='replace', path='/spec/runStrategy', value='Halted')]))

    def interrupt_partial(self, name, vm_uid, vmi_uid, pod_uid, fault, console):
        # Re-read exact workers and logs immediately before stopping; a marker
        # retained after timeout is not proof of host-triggered interruption.
        vm = self.get('vm', name)
        vmi = self.get('vmi', name)
        pods = json.loads(self.command('get', 'pods', '-l', 'kubevirt.io/created-by=' + vmi_uid, '-o', 'json').stdout)['items']
        if len(pods) != 1:
            raise ValueError('exactly one live launcher required before interruption')
        pod = pods[0]
        console = self.command('logs', pod['metadata']['name'], '-c', 'guest-console-log', '--tail=-1', '--limit-bytes=' + str(LOG_LIMIT)).stdout
        validate_fault_running(vm, vmi, pod, vm_uid, vmi_uid, pod_uid, self.args, console)
        if fault_from_console(console, self.args) != fault:
            raise ValueError('fault marker changed before interruption')
        self.save('interruption-pre-halt.json', dict(observedAt=time.time(), vm=vm, vmi=vmi, pod=pod, fault=fault))
        self.record_console(console)
        self.save('fault-ready.json', fault)
        self.halt(name, vm_uid)
        deadline = time.monotonic() + 300
        claims = [i for i in self.inventory if i['kind'] == 'PersistentVolumeClaim']
        while time.monotonic() < deadline:
            current = self.get('vm', name)
            self.owned(current, vm_uid)
            if current['spec']['runStrategy'] != 'Halted':
                raise ValueError('owned VM did not retain halted strategy')
            for claim in claims:
                self.owned(self.get('pvc', claim['name']), claim['uid'])
            # No label selector: unrelated workload references also block retry.
            vmis = json.loads(self.command('get', 'vmi', '-o', 'json').stdout)['items']
            pods = json.loads(self.command('get', 'pods', '-o', 'json').stdout)['items']
            self.save('interruption-writer-observation.json', dict(vmis=vmis, pods=pods))
            if writers_stopped(vmis, pods, {c['name'] for c in claims}, vm_uid, vmi_uid, pod_uid):
                try:
                    result_from_console(console, self.args)
                except ValueError as error:
                    rejection = str(error)
                else:
                    raise ValueError('fault run unexpectedly produced accepted success')
                self.save('interruption.json', dict(runId=self.args.run_id, vmUid=vm_uid,
                    vmiUid=vmi_uid, podUid=pod_uid, claims=claims, fault=fault,
                    writerCessationConfirmed=True, conversionSuccessAccepted=False,
                    completionRejection=rejection, retryRequiresFreshClaims=True))
                return
            time.sleep(5)
        raise TimeoutError('writer cessation unproven; retry prohibited')

    def capture(self, vm_name):
        requests = [('vm-final.json', ('get', 'vm', vm_name, '-o', 'json'))]
        requests += [(resource + '-final.json', ('get', resource, '-l', LABEL + '=' + self.args.run_id, '-o', 'json'))
                     for resource in ['vmi', 'pods', 'pvc', 'secrets']]
        requests.append(('events.json', ('get', 'events', '--field-selector', 'involvedObject.name=' + vm_name, '-o', 'json')))
        complete = True
        for filename, argv in requests:
            try:
                self.save(filename, json.loads(self.command(*argv).stdout))
            except Exception as error:
                complete = False
                self.diagnostic_error('capture:' + filename, error)
        return complete

    def execute(self, objects):
        vm = objects[-1]
        name = vm['metadata']['name']
        # Fail before mutations if namespace/storage/platform discovery is unavailable.
        self.save('namespace.json', self.get('namespace', NAMESPACE))
        storage = self.get('storageclass', 'ontap-san')
        version = self.get('clusterversion', 'version')
        virtualization = json.loads(self.command('get', 'hyperconverged', '-A', '-o', 'json').stdout)
        nodes = json.loads(self.command('get', 'nodes', '-o', 'json').stdout)
        self.save('storageclass.json', storage)
        self.save('platform.json', version)
        self.save('virtualization.json', virtualization)
        self.save('nodes.json', nodes)
        validate_platform(version, storage, virtualization, nodes)
        self.save('storageprofile.json', self.get('storageprofile', 'ontap-san'))
        for obj in objects:
            admitted = json.loads(self.command('create', '--dry-run=server', '-f', '-', '-o', 'json', data=json.dumps(obj)).stdout)
            self.save(obj['metadata']['name'] + '-dryrun.json', admitted)
            expected = {k: obj[k] for k in ('spec', 'data', 'type', 'immutable') if k in obj}
            if not contains(admitted, expected):
                raise ValueError('dry-run admission changed submitted constraints')
            if obj['kind'] == 'VirtualMachine':
                validate_vm_security(admitted)
        vm_uid = None
        deadline = time.monotonic() + self.args.build_seconds + 600
        console, pod_uid, vmi_uid = '', None, None
        try:
            for obj in objects:
                created = self.create(obj)
                if obj['kind'] == 'VirtualMachine':
                    vm_uid = created['metadata']['uid']
                    validate_vm_security(created)
                expected = {k: obj[k] for k in ('spec', 'data', 'type', 'immutable') if k in obj}
                if not contains(created, expected):
                    raise ValueError('admission changed submitted resource constraints')
            while time.monotonic() < deadline:
                current = self.get('vm', name)
                self.owned(current, vm_uid)
                validate_vm_security(current)
                if not contains(current['spec'], vm['spec']):
                    raise ValueError('VM constraints changed during observation')
                for item, expected in zip(self.inventory[:-1], objects[:-1]):
                    actual = self.get(item['kind'], item['name'])
                    self.owned(actual, item['uid'])
                    constraints = {k: expected[k] for k in ('spec', 'data', 'type', 'immutable') if k in expected}
                    if not contains(actual, constraints):
                        raise ValueError('claim or cloud-init constraints changed')
                vmis = json.loads(self.command('get', 'vmi', '-l', LABEL + '=' + self.args.run_id, '-o', 'json').stdout)['items']
                if len(vmis) > 1:
                    raise ValueError('multiple VMIs for one experiment')
                terminal = False
                pod = None
                if vmis:
                    vmi = vmis[0]
                    if not any(o['uid'] == vm_uid for o in vmi['metadata'].get('ownerReferences', [])):
                        raise ValueError('VMI owner mismatch')
                    vmi_uid = vmi_uid or vmi['metadata']['uid']
                    self.owned(vmi, vmi_uid)
                    self.save('vmi-observed.json', vmi)
                    validate_runtime(vm, vmi)
                    terminal = vmi.get('status', {}).get('phase') in ('Succeeded', 'Failed')
                    pods = json.loads(self.command('get', 'pods', '-l', 'kubevirt.io/created-by=' + vmi_uid, '-o', 'json').stdout)['items']
                    if len(pods) > 1:
                        raise ValueError('multiple launcher pods')
                    if pods:
                        pod = pods[0]
                        pod_uid = pod_uid or pod['metadata']['uid']
                        if pod['metadata']['uid'] != pod_uid:
                            raise ValueError('launcher replacement')
                        self.save('launcher-observed.json', pod)
                        validate_runtime(vm, vmi, pod)
                        containers = pod['spec'].get('containers', []) + pod['spec'].get('initContainers', [])
                        names = [c['name'] for c in containers]
                        if 'guest-console-log' in names:
                            logs = self.command('logs', pod['metadata']['name'], '-c', 'guest-console-log', '--tail=-1', '--limit-bytes=' + str(LOG_LIMIT), optional=True)
                            if logs.returncode == 0:
                                new = logs.stdout
                                self.record_console(new)
                                console = new
                if getattr(self.args, 'test_fault_after_partial_copy', False):
                    fault = fault_from_console(console, self.args)
                    if fault is not None:
                        self.interrupt_partial(name, vm_uid, vmi_uid, pod_uid, fault, console)
                        return
                if terminal:
                    if vmi['status']['phase'] != 'Succeeded':
                        raise ValueError('VMI did not shut down successfully')
                    if pod is None or pod.get('status', {}).get('phase') != 'Succeeded':
                        if pod is not None and pod.get('status', {}).get('phase') == 'Failed':
                            raise ValueError('launcher did not terminate successfully')
                        time.sleep(10)
                        continue
                    result = result_from_console((self.directory / 'console.log').read_text(), self.args)
                    if not self.capture(name):
                        raise RuntimeError('final evidence capture incomplete')
                    self.save('result.json', result)
                    return
                time.sleep(10)
            raise TimeoutError('observation timed out; all claims retained')
        except Exception:
            # A lost VM create response may have been recovered into inventory.
            vm_uid = vm_uid or next((i['uid'] for i in self.inventory if i['kind'] == 'VirtualMachine'), None)
            if vm_uid is not None:
                try:
                    self.halt(name, vm_uid)
                except Exception as halt_error:
                    self.diagnostic_error('halt', halt_error)
            raise
        finally:
            self.capture(name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['render', 'run'])
    parser.add_argument('--context', required=True)
    parser.add_argument('--source', required=True)
    parser.add_argument('--worker', required=True)
    parser.add_argument('--run-id', default=str(uuid.uuid4()))
    parser.add_argument('--build-seconds', type=int, default=3600)
    parser.add_argument('--evidence-dir', type=Path, required=True)
    parser.add_argument('--test-fault-after-partial-copy', action='store_true',
                        help='test only: fsync 64MiB, halt owned VM, prove writer cessation; never report conversion success')
    args = parser.parse_args()
    objects = manifests(args)
    args.evidence_dir.mkdir(parents=True, exist_ok=False)
    (args.evidence_dir / 'manifest.yaml').write_text(yaml.safe_dump_all(objects, sort_keys=False))
    (args.evidence_dir / 'inputs.json').write_text(json.dumps(vars(args), default=str, indent=2))
    if args.mode == 'run':
        Run(args, args.evidence_dir).execute(objects)
    print('Evidence: ' + str(args.evidence_dir))


if __name__ == '__main__':
    main()
