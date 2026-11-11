"""Bounded pinned-manifest sizing; no registry compressed-size inference."""
import json
import os
import re
import selectors
import subprocess
import time

LIMIT = 2 * 1024 * 1024


def unique(pairs):
    value = {}
    for key, item in pairs:
        if key in value:
            raise ValueError('duplicate manifest key')
        value[key] = item
    return value


def raw_bytes(data):
    if not data or len(data) > LIMIT:
        raise ValueError('bounded manifest')
    manifest = json.loads(data, object_pairs_hook=unique)
    if manifest.get('version') != '2':
        raise ValueError('manifest version')
    stages = [(pipeline.get('name'), stage.get('options'))
              for pipeline in manifest.get('pipelines', [])
              for stage in pipeline.get('stages', [])
              if stage.get('type') == 'org.osbuild.truncate']
    if len(stages) != 1 or stages[0][0] != 'image':
        raise ValueError('raw pipeline')
    options = stages[0][1]
    if not isinstance(options, dict) or set(options) != {'filename', 'size'} or options['filename'] != 'disk.raw' or not isinstance(options['size'], str) or not re.fullmatch(r'[1-9][0-9]{0,18}', options['size']):
        raise ValueError('raw geometry')
    size = int(options['size'])
    if size % 512:
        raise ValueError('raw alignment')
    return size


def check_build(args, cfg):
    command = list(args)
    command[command.index('build')] = 'manifest'
    for flag in ('--cache', '--output-dir'):
        index = command.index(flag)
        del command[index:index+2]
    process = subprocess.Popen(command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                               stderr=subprocess.DEVNULL)
    data = bytearray()
    deadline = time.monotonic() + min(900, cfg['deadlineSeconds'])
    try:
        with selectors.DefaultSelector() as selector:
            selector.register(process.stdout, selectors.EVENT_READ)
            while True:
                if time.monotonic() >= deadline:
                    raise ValueError('planning deadline')
                if not selector.select(min(1, deadline-time.monotonic())):
                    continue
                chunk = os.read(process.stdout.fileno(), min(65536, LIMIT+1-len(data)))
                if not chunk:
                    break
                data.extend(chunk)
                if len(data) > LIMIT:
                    raise ValueError('bounded manifest')
        if process.wait(timeout=max(0.01, deadline-time.monotonic())) != 0:
            raise ValueError('planning failed')
        size = raw_bytes(data)
        if size != cfg['artifactBytes'] or size > cfg['outputBytes']:
            raise ValueError('changed sizing')
        return size
    finally:
        if process.poll() is None:
            process.kill()
            process.wait()
        process.stdout.close()
