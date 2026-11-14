#!/usr/bin/env python3
"""Compose and anonymously verify the reusable outer appliance inside a restricted Pod."""
import gzip
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import tarfile

spec = importlib.util.spec_from_file_location('pack', Path(__file__).with_name('oci-pack.py'))
pack = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pack)
REPO = pack.REPOSITORY
BASE = 'quay.io/raffaelespazzoli/soteria-ip-rewrite@sha256:76455b663173f8406730f2b6e7853b9c232817dbe89e7bdbd1241af7320e03da'
HELPER = 'quay.io/kubevirt/virt-launcher@sha256:66f02bfd67bfdbe59ea9c0139270d9efba4e1491e1ef81bccde5bd6c7794333d'


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def pull(image, path):
    pack.command(['skopeo', 'copy', '--src-no-creds', '--preserve-digests', 'docker://'+image, 'oci:'+str(path)+':image'], 1200)
    index = json.loads((path/'index.json').read_text())
    descriptor = index['manifests'][0]
    if len(index['manifests']) != 1 or descriptor['digest'] != image.split('@')[1]:
        raise ValueError('manifest identity mismatch')
    blobs = path/'blobs/sha256'
    manifest_path = blobs/descriptor['digest'].split(':')[1]
    if sha(manifest_path) != descriptor['digest'].split(':')[1]:
        raise ValueError('manifest hash mismatch')
    manifest = json.loads(manifest_path.read_text())
    for desc in [manifest['config'], *manifest['layers']]:
        file = blobs/desc['digest'].split(':')[1]
        if file.stat().st_size != desc['size'] or sha(file) != desc['digest'].split(':')[1]:
            raise ValueError('blob hash mismatch')
    config = json.loads((blobs/manifest['config']['digest'].split(':')[1]).read_text())
    if len(config['rootfs']['diff_ids']) != len(manifest['layers']):
        raise ValueError('layer count mismatch')
    for desc, diff in zip(manifest['layers'], config['rootfs']['diff_ids']):
        with gzip.open(blobs/desc['digest'].split(':')[1], 'rb') as stream:
            if 'sha256:'+hashlib.file_digest(stream, 'sha256').hexdigest() != diff:
                raise ValueError('diffID mismatch')
    return manifest, config


def compose():
    raw = Path('/config/request.json').read_bytes()
    if len(raw) > 8192:
        raise ValueError('config bound')
    cfg = json.loads(raw)
    if set(cfg) != {'diskImage', 'diskBytes', 'diskSHA256', 'launcherSHA256', 'destination', 'runId'} or not re.fullmatch(re.escape(REPO)+r'@sha256:[a-f0-9]{64}', cfg['diskImage']) or not re.fullmatch(re.escape(REPO)+r':story113-[a-f0-9]{8}-cluster-outer', cfg['destination']) or type(cfg['diskBytes']) is not int or not 1048576 <= cfg['diskBytes'] <= 21474836480 or any(not re.fullmatch(r'[a-f0-9]{64}',cfg[k]) for k in ['diskSHA256','launcherSHA256']):
        raise ValueError('unsupported reusable composition')
    launcher, helper = Path('/composition/appliance-launcher'), Path('/composition/virtiofsd')
    if sha(launcher) != cfg['launcherSHA256']:
        raise ValueError('launcher hash mismatch')
    print('appliance-compose stage=anonymous-input-verification', flush=True)
    disk_path, base_path = Path('/work/disk'), Path('/work/outer')
    disk_manifest, _ = pull(cfg['diskImage'], disk_path)
    base_manifest, base_config = pull(BASE, base_path)
    if len(disk_manifest['layers']) != 1:
        raise ValueError('disk layer count')
    disk_blob = disk_path/'blobs/sha256'/disk_manifest['layers'][0]['digest'].split(':')[1]
    print('appliance-compose stage=compose-verified-disk', flush=True)
    layer = Path('/work/outer-layer.gz')
    with tarfile.open(disk_blob, 'r:gz') as source, layer.open('xb') as output:
        if source.getnames() != ['disk', 'disk/disk.img']:
            raise ValueError('unexpected disk image entries')
        entry = source.getmember('disk/disk.img')
        if not entry.isfile() or entry.size != cfg['diskBytes'] or (entry.uid,entry.gid,entry.mode)!=(107,107,0o440):
            raise ValueError('disk entry mismatch')
        reader = pack.HashReader(source.extractfile(entry))
        with gzip.GzipFile(fileobj=output, mode='wb', filename='', mtime=0, compresslevel=1) as compressed:
            hashed = pack.HashWriter(compressed)
            with tarfile.open(fileobj=hashed, mode='w|', format=tarfile.PAX_FORMAT) as archive:
                for name in ['appliance','usr','usr/local','usr/local/bin','usr/libexec']:
                    item=tarfile.TarInfo(name); item.type=tarfile.DIRTYPE;item.mode=0o755;archive.addfile(item)
                item=tarfile.TarInfo('appliance/disk.raw');item.mode=0o444;item.size=cfg['diskBytes'];archive.addfile(item,reader)
                for path,name in [(launcher,'usr/local/bin/appliance-launcher'),(helper,'usr/libexec/virtiofsd')]:
                    item=tarfile.TarInfo(name);item.mode=0o555;item.size=path.stat().st_size
                    with path.open('rb') as stream:archive.addfile(item,stream)
        output.flush();os.fsync(output.fileno())
    if reader.count != cfg['diskBytes'] or reader.digest.hexdigest() != cfg['diskSHA256']:
        raise ValueError('raw disk mismatch; publication prohibited')
    blobs=base_path/'blobs/sha256'
    def blob(value):
        data=json.dumps(value,sort_keys=True,separators=(',',':')).encode();digest=hashlib.sha256(data).hexdigest();(blobs/digest).write_bytes(data);return dict(digest='sha256:'+digest,size=len(data))
    layer_digest=sha(layer);layer_size=layer.stat().st_size;layer.rename(blobs/layer_digest)
    base_config['rootfs']['diff_ids'].append('sha256:'+hashed.digest.hexdigest())
    runtime=base_config.setdefault('config',{});runtime['Entrypoint']=['/usr/local/bin/appliance-launcher'];runtime.pop('Cmd',None)
    runtime['Env']=[e for e in runtime.get('Env',[]) if not e.startswith(('HOME=','TMPDIR='))]+['HOME=/work','TMPDIR=/work']
    runtime.setdefault('Labels',{})['bootc-volume-populator.redhat-cop.com.appliance-contract']='3'
    base_config.setdefault('history',[]).append(dict(created_by='verified reusable OS and pinned Go launcher/helper composition'))
    config=blob(base_config);config['mediaType']='application/vnd.oci.image.config.v1+json'
    manifest=blob(dict(schemaVersion=2,mediaType='application/vnd.oci.image.manifest.v1+json',config=config,layers=base_manifest['layers']+[dict(mediaType='application/vnd.oci.image.layer.v1.tar+gzip',digest='sha256:'+layer_digest,size=layer_size)]))
    manifest['mediaType']='application/vnd.oci.image.manifest.v1+json';manifest['annotations']={'org.opencontainers.image.ref.name':'image'}
    (base_path/'index.json').write_text(json.dumps(dict(schemaVersion=2,manifests=[manifest])))
    print('appliance-compose stage=publish',flush=True)
    pack.command(['skopeo','copy','--preserve-digests','--authfile','/credentials/auth.json','oci:'+str(base_path)+':image','docker://'+cfg['destination']],1800)
    image=REPO+'@'+manifest['digest']
    # Remove local composed blobs so anonymous verification must fetch every byte.
    shutil.rmtree(base_path);shutil.rmtree(disk_path)
    print('appliance-compose stage=anonymous-output-verification',flush=True)
    verified, _ = pull(image,Path('/work/anonymous'))
    if verified['layers'][-1]['digest']!='sha256:'+layer_digest:
        raise ValueError('published output layer mismatch')
    with tarfile.open(Path('/work/anonymous/blobs/sha256')/layer_digest,'r:gz') as archive:
        item=archive.getmember('appliance/disk.raw')
        if not item.isfile() or item.size!=cfg['diskBytes'] or item.mode!=0o444 or hashlib.file_digest(archive.extractfile(item),'sha256').hexdigest()!=cfg['diskSHA256']:
            raise ValueError('anonymous disk mismatch')
        for name,expected in [('usr/local/bin/appliance-launcher',cfg['launcherSHA256']),('usr/libexec/virtiofsd',sha(helper))]:
            if hashlib.file_digest(archive.extractfile(name),'sha256').hexdigest()!=expected:raise ValueError('anonymous runtime mismatch')
    result=dict(schemaVersion=1,runId=cfg['runId'],applianceImage=image,containerDisk=cfg['diskImage'],diskBytes=cfg['diskBytes'],diskSHA256=cfg['diskSHA256'],launcherSHA256=cfg['launcherSHA256'],helperSHA256=sha(helper),baseImage=BASE,helperImage=HELPER,anonymousInputVerified=True,anonymousOuterPull=True,anonymousRawHashVerified=True)
    wire=json.dumps(result,sort_keys=True)
    if len(wire)>2048:raise ValueError('result bound')
    Path('/dev/termination-log').write_text(wire);print('appliance-compose stage=verified',flush=True)


if __name__ == '__main__':
    try:compose()
    except Exception as error:
        print('appliance-compose failed class='+type(error).__name__,flush=True)
        raise SystemExit(1)
