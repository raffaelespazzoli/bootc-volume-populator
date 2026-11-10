#!/usr/bin/env python3
"""Convert only the public reusable worker OS using the isolated VM experiment.

This bootstrap is independent of the deployed provider. Its serial result is
build evidence only, never a production v2 completion protocol.
"""
import copy
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'prototype' / 'vm'))
import experiment

original_validate = experiment.validate


def validate(args):
    if not re.fullmatch(r'quay\.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:[a-f0-9]{64}', args.source):
        raise ValueError('bootstrap requires pinned public worker OS repository')
    # Reuse every existing UUID/deadline/context/builder check. Only the source
    # repository differs from the ordinary public test-image experiment.
    checked = copy.copy(args)
    checked.source = args.source.replace('/bootc-volume-upload-worker@', '/bootc-volume-upload-test@')
    original_validate(checked)


if __name__ == '__main__':
    experiment.validate = validate
    experiment.main()
