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

import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('legacy_checksums', Path(__file__).with_name('validate-legacy-checksums.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class LegacyChecksumsTest(unittest.TestCase):
    def test_matches_every_signed_asset_and_preserves_extra_packages(self):
        manifest = {'assets': [{'name': 'install.sh', 'sha256': 'a' * 64}, {'name': 'helper', 'sha256': 'b' * 64}]}
        module.validate(manifest, 'a' * 64 + '  install.sh\n' + 'b' * 64 + ' *helper\n' + 'c' * 64 + '  package.deb\n')

    def test_rejects_missing_changed_duplicate_or_malformed_records(self):
        manifest = {'assets': [{'name': 'install.sh', 'sha256': 'a' * 64}]}
        valid = 'a' * 64 + '  install.sh\n'
        for text in ['', 'b' * 64 + '  install.sh\n', valid + valid, valid + 'a' * 64 + ' *install.sh\n', 'g' * 64 + '  install.sh\n', 'a' * 64 + '\n']:
            with self.subTest(text=text), self.assertRaises(ValueError):
                module.validate(manifest, text)


if __name__ == '__main__':
    unittest.main()
