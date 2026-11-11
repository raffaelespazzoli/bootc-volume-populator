"""Sample bounded guest diagnostics; never part of the outcome wire format."""
import json
import os
from pathlib import Path
import threading
import time


class Measurement:
    def __init__(self):
        self.start = time.monotonic()
        self.stop = threading.Event()
        self.values = dict(schemaVersion=1, sampleIntervalSeconds=1, samples=0,
                           scratchUsedPeakBytes=0, memoryUsedPeakBytes=0, samplingErrors=False)
        try:
            self.cpu_start = self.cpu()
        except Exception:
            self.cpu_start = None
            self.values['samplingErrors'] = True
        self.thread = threading.Thread(target=self.sample, daemon=True)
        self.thread.start()

    @staticmethod
    def cpu():
        fields = [int(x) for x in Path('/proc/stat').read_text().splitlines()[0].split()[1:9]]
        return sum(fields), fields[3]+fields[4]

    def sample(self):
        while not self.stop.is_set():
            try:
                memory = {line.split(':')[0]: int(line.split()[1])*1024
                          for line in Path('/proc/meminfo').read_text().splitlines()
                          if line.startswith(('MemTotal:', 'MemAvailable:'))}
                self.values['guestMemoryBytes'] = memory['MemTotal']
                self.values['memoryUsedPeakBytes'] = max(self.values['memoryUsedPeakBytes'], memory['MemTotal']-memory['MemAvailable'])
                if os.path.ismount('/var/lib/bootc-scratch'):
                    fs = os.statvfs('/var/lib/bootc-scratch')
                    self.values['scratchFilesystemBytes'] = fs.f_blocks*fs.f_frsize
                    self.values['scratchUsedPeakBytes'] = max(self.values['scratchUsedPeakBytes'], (fs.f_blocks-fs.f_bfree)*fs.f_frsize)
                self.values['samples'] += 1
            except Exception:
                self.values['samplingErrors'] = True
            self.stop.wait(1)

    def finish(self):
        self.stop.set()
        self.thread.join(timeout=2)
        self.values['elapsedSeconds'] = round(time.monotonic()-self.start, 3)
        try:
            if self.cpu_start is not None:
                total, idle = self.cpu()
                elapsed_ticks = total-self.cpu_start[0]
                if elapsed_ticks > 0:
                    self.values['guestCPUNonIdleFraction'] = round(1-(idle-self.cpu_start[1])/elapsed_ticks, 6)
            raw = json.dumps(self.values, separators=(',', ':'))
            if len(raw) <= 2048:
                with open('/dev/console', 'w') as console:
                    console.write('BOOTC_STORAGE_MEASUREMENT ' + raw + '\n')
        except Exception:
            pass
