#!/usr/bin/env python3
"""Offline malformed-artifact regressions for both standalone GPT verifiers."""
import hashlib
import importlib.util
import io
from pathlib import Path
import struct
import tempfile
import unittest
import zlib

ROOT = Path(__file__).resolve().parents[2]


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


writer = load('artifact_gpt', 'hack/prototype/verify-disk.py')
reader = load('persisted_gpt', 'hack/prototype/vm/guest-verify.py')


def fix_header_crc(header):
    struct.pack_into('<I', header, 16, 0)
    length = struct.unpack_from('<I', header, 12)[0]
    struct.pack_into('<I', header, 16, zlib.crc32(header[:length]))
    return header


def header(current, backup, first, last, table_lba, count, entry_size, table_crc):
    value = bytearray(512)
    value[:8] = b'EFI PART'
    struct.pack_into('<II', value, 8, 0x10000, 92)
    struct.pack_into('<QQQQ', value, 24, current, backup, first, last)
    value[56:72] = b'd' * 16
    struct.pack_into('<QIII', value, 72, table_lba, count, entry_size, table_crc)
    return fix_header_crc(value)


def protective_mbr(size):
    data = bytearray(512)
    data[510:512] = b'\x55\xaa'
    data[450] = 0xEE
    struct.pack_into('<II', data, 454, 1, min(size // 512 - 1, 0xFFFFFFFF))
    return data


def artifact(ranges=((34, 100), (101, 200))):
    size = 1048576
    sectors = size // 512
    data = bytearray(size)
    data[:512] = protective_mbr(size)
    table = bytearray(256)
    for index, (start, end) in enumerate(ranges):
        table[index * 128:index * 128 + 16] = b'p' * 16
        struct.pack_into('<QQ', table, index * 128 + 32, start, end)
    crc = zlib.crc32(table)
    data[1024:1280] = table
    data[-1024:-768] = table
    data[512:1024] = header(1, sectors - 1, 34, sectors - 3, 2, 2, 128, crc)
    data[-512:] = header(sectors - 1, 1, 34, sectors - 3, sectors - 2, 2, 128, crc)
    return data


class GPTIntegrity(unittest.TestCase):
    def verify_both(self, data):
        with tempfile.TemporaryDirectory() as directory:
            (Path(directory) / 'disk.raw').write_bytes(data)
            output = writer.inspect(directory)
        expected = dict(bytes=len(data), sha256=hashlib.sha256(data).hexdigest())
        self.assertEqual(output['sha256'], expected['sha256'])
        # A valid backup remains at the artifact boundary, not the larger PVC end.
        self.assertEqual(reader.verify_stream(io.BytesIO(data + b'additional capacity'), expected), expected)

    def reject_both(self, data, message):
        with tempfile.TemporaryDirectory() as directory:
            (Path(directory) / 'disk.raw').write_bytes(data)
            with self.assertRaisesRegex(ValueError, message):
                writer.inspect(directory)
        # Recompute expected checksum so structural rejection cannot rely on hash mismatch.
        expected = dict(bytes=len(data), sha256=hashlib.sha256(data).hexdigest())
        with self.assertRaisesRegex(ValueError, message):
            reader.verify_stream(io.BytesIO(data), expected)

    def test_valid_adjacent_and_unsorted_partitions(self):
        self.verify_both(artifact())
        self.verify_both(artifact(((101, 200), (34, 100))))

    def test_missing_or_malformed_protective_mbr(self):
        for offset, value in [(450, 0), (450, 0x83), (446, 0x80),
                              (454, 0), (454, 2), (458, 0),
                              (458, 2046), (458, 2048)]:
            with self.subTest(offset=offset, value=value):
                data = artifact()
                if offset in (454, 458):
                    struct.pack_into('<I', data, offset, value)
                else:
                    data[offset] = value
                self.reject_both(data, 'protective MBR')
        data = artifact()
        data[446:510] = bytes(64)
        self.reject_both(data, 'protective MBR')
        data = artifact()
        data[466] = 0x83
        self.reject_both(data, 'protective MBR')

    def test_protective_coverage_saturation(self):
        # Exercise the 32-bit boundary without allocating a multi-terabyte image.
        for sectors in (0xFFFFFFFF, 0x100000000, 0x100000001):
            size = sectors * 512
            for module in (writer, reader):
                with self.subTest(sectors=sectors, module=module.__name__):
                    mbr = protective_mbr(size)
                    module.verify_protective_mbr(mbr, size)
                    struct.pack_into('<I', mbr, 458, min(sectors - 1, 0xFFFFFFFF) - 1)
                    with self.assertRaisesRegex(ValueError, 'coverage'):
                        module.verify_protective_mbr(mbr, size)

    def test_backup_header_checksum(self):
        data = artifact()
        data[-512 + 16] ^= 1
        self.reject_both(data, 'header checksum')

    def test_backup_table_checksum(self):
        data = artifact()
        data[-1024 + 20] ^= 1
        self.reject_both(data, 'table checksum')

    def test_backup_identity_and_table_shape(self):
        for offset, fmt, value in [(56, '<Q', 123), (24, '<Q', 1), (80, '<I', 1), (84, '<I', 256)]:
            with self.subTest(offset=offset):
                data = artifact()
                backup = bytearray(data[-512:])
                struct.pack_into(fmt, backup, offset, value)
                data[-512:] = fix_header_crc(backup)
                self.reject_both(data, 'identity or bounds')

    def test_different_valid_backup_table(self):
        data = artifact()
        data[-1024 + 20] ^= 1
        backup = bytearray(data[-512:])
        struct.pack_into('<I', backup, 88, zlib.crc32(data[-1024:-768]))
        data[-512:] = fix_header_crc(backup)
        self.reject_both(data, 'identity or bounds|tables differ')

    def test_overlap_including_shared_endpoint(self):
        for ranges in [((34, 100), (100, 200)), ((34, 200), (40, 50)), ((101, 200), (34, 110))]:
            with self.subTest(ranges=ranges):
                self.reject_both(artifact(ranges), 'overlapping')

    def test_oversized_table_is_rejected_before_read(self):
        size = 8 * 1024 ** 3
        sectors = size // 512
        count, entry_size = 4096, 65536
        table_sectors = count * entry_size // 512
        first, last = table_sectors + 2, sectors - table_sectors - 2
        primary = header(1, sectors - 1, first, last, 2, count, entry_size, 0)
        secondary = header(sectors - 1, 1, first, last, last + 1, count, entry_size, 0)
        mbr = protective_mbr(size)

        class HeaderOnlyStream:
            position = 0
            def seek(self, offset):
                self.position = offset
            def read(self, amount):
                if amount > 512:
                    raise AssertionError('unbounded table allocation attempted')
                return {0: mbr, 512: primary, size - 512: secondary}[self.position]

        for module in (writer, reader):
            with self.subTest(module=module.__name__):
                with self.assertRaisesRegex(ValueError, 'table shape'):
                    module.verify_gpt(HeaderOnlyStream(), size)


if __name__ == '__main__':
    unittest.main()
