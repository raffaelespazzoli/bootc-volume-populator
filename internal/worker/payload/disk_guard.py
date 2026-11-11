#!/usr/bin/env python3
"""Select only unmounted whole guest disks with exact unique serials."""
import json
import subprocess
import sys


def select(data, serial, expected_size, minimum=False):
    matches = []
    def walk(nodes):
        for node in nodes:
            if node.get('serial') == serial:
                matches.append(node)
            walk(node.get('children', []))
    walk(data['blockdevices'])
    if len(matches) != 1:
        raise ValueError('missing or ambiguous disk serial')
    disk = matches[0]
    if (disk.get('type') != 'disk' or disk.get('ro') or
            (not 0 < int(disk['size']) <= 9223372036854775807 or int(disk['size']) % 512 or (int(disk['size']) < expected_size if minimum else int(disk['size']) != expected_size)) or disk.get('children') or
            any(disk.get('mountpoints') or []) or disk.get('fstype')):
        raise ValueError('disk is not a fresh unmounted whole device of expected size')
    path = disk['path']
    if not path.startswith('/dev/vd') or not path[7:].isalpha():
        raise ValueError('unexpected guest disk path')
    return path


if __name__ == '__main__':
    inventory = json.loads(subprocess.check_output([
        'lsblk', '--json', '--bytes', '--paths', '--output',
        'PATH,TYPE,SIZE,SERIAL,RO,MOUNTPOINTS,FSTYPE']))
    print(select(inventory, sys.argv[1], int(sys.argv[2]), len(sys.argv) > 3 and sys.argv[3] == "minimum"))
