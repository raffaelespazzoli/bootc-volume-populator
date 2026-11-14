#!/usr/bin/env python3
"""Require measured scratch exhaustion, not just an arbitrary failed conversion."""
import argparse
import json
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    run = json.loads((args.evidence/'run.json').read_text())
    failed = json.loads((args.evidence/'failure-result.json').read_text())
    if failed.get('passed') is not True or failed.get('writerUID') != run['uid'] or failed.get('noSuccessfulReadback') is not True or failed.get('interrupted'):
        raise ValueError('missing actual uninterrupted failure evidence')
    result = failed.get('result') or {}
    if result.get('outcome') != 'failed' or result.get('converterExitCode', 0) == 0 or result.get('category') not in ('ConversionFailed', 'InsufficientCapacity') or result.get('bytes') != 0:
        raise ValueError('unexpected exhaustion result')
    markers = [json.loads(line.split(' ', 1)[1]) for line in (args.evidence/'console.log').read_text().splitlines() if line.startswith('BOOTC_APPLIANCE_MEASUREMENT ')]
    if len(markers) != 1:
        raise ValueError('exact measured resource outcome required')
    measurement = markers[0]
    total, peak = measurement['scratchFilesystemBytes'], measurement['scratchUsedPeakBytes']
    if measurement.get('samplingErrors') is not False or measurement.get('samples', 0) < 2 or not 0 < total <= run['config']['scratchBytes'] or not total*0.95 <= peak <= total:
        raise ValueError('generic failure does not prove actual scratch exhaustion')
    (args.evidence/'exhaustion-audit.json').write_text(json.dumps(dict(passed=True, writerUID=run['uid'], scratchFilesystemBytes=total, scratchUsedPeakBytes=peak, outputAccepted=False, scope='measured disposable scratch filled; no universal minimum inferred'), indent=2))


if __name__ == '__main__':
    main()
