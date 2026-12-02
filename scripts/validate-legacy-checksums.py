#!/usr/bin/env python3
# Copyright 2026 PingCAP, Inc.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Check legacy checksum consistency after the signed manifest is verified."""
import json
from pathlib import Path
import stat
import sys


def validate(manifest, text):
    entries = {}
    for line in text.splitlines():
        if not line.strip():
            continue
        fields = line.split()
        if len(fields) != 2:
            raise ValueError('Invalid legacy checksum record')
        digest, name = fields[0], fields[1].removeprefix('*')
        if len(digest) != 64 or any(c not in '0123456789abcdefABCDEF' for c in digest) or name in entries:
            raise ValueError('Invalid or duplicate legacy checksum record')
        entries[name] = digest.lower()
    for item in manifest['assets']:
        if entries.get(item['name']) != item['sha256'].lower():
            raise ValueError('Legacy checksums do not match signed release bytes')


def read_bounded(path, limit):
    if not stat.S_ISREG(path.lstat().st_mode):
        raise ValueError('Release metadata must be a regular file')
    with path.open('rb') as source:
        data = source.read(limit + 1)
    if len(data) > limit:
        raise ValueError('Release metadata exceeds size limit')
    return data


def main():
    if len(sys.argv) != 2:
        raise ValueError('Expected one release artifact directory')
    directory = Path(sys.argv[1])
    manifest = json.loads(read_bounded(directory / 'release-manifest.json', 64 << 10))
    checksums = read_bounded(directory / 'checksums.txt', 1 << 20).decode('utf-8')
    validate(manifest, checksums)


if __name__ == '__main__':
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError):
        raise SystemExit('Legacy checksum validation failed')
