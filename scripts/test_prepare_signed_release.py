import copy
import json
import os
import subprocess
import tempfile
from contextlib import chdir
from unittest import mock
import sys
import unittest
from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path

sys.dont_write_bytecode = True

spec = spec_from_file_location('prepare', Path(__file__).with_name('prepare-signed-release.py'))
prepare = module_from_spec(spec)
spec.loader.exec_module(prepare)


class ProvenanceTest(unittest.TestCase):
    def test_build_identity(self):
        repository = 'tidbcloud/tidbcloud-cli'
        run = {'event': 'push', 'status': 'completed', 'conclusion': 'success',
               'path': '.github/workflows/release.yml', 'head_sha': 'a' * 40,
               'repository': {'full_name': repository}, 'head_repository': {'full_name': repository}}
        metadata = {'version': 'v1.2.3', 'commit': 'a' * 40}
        self.assertEqual(('v1.2.3', 'a' * 40), prepare.validate(run, metadata, repository))
        for field, value in [('event', 'pull_request'), ('conclusion', 'failure'),
                             ('status', 'in_progress'), ('path', 'other.yml'),
                             ('head_sha', 'b' * 40), ('repository', {}), ('head_repository', {})]:
            altered = copy.deepcopy(run)
            altered[field] = value
            with self.assertRaises(ValueError):
                prepare.validate(altered, metadata, repository)
        for field, value in [('version', 'v1.2.3$(id)'), ('version', '../escape'),
                             ('commit', 'b' * 40), ('commit', 'a' * 39)]:
            altered = dict(metadata)
            altered[field] = value
            with self.assertRaises(ValueError):
                prepare.validate(run, altered, repository)



    def test_git_provenance_fences(self):
        repository = 'tidbcloud/tidbcloud-cli'
        commit = 'a' * 40
        run = {'event': 'push', 'status': 'completed', 'conclusion': 'success',
               'path': '.github/workflows/release.yml', 'head_sha': commit,
               'repository': {'full_name': repository}, 'head_repository': {'full_name': repository}}
        for scenario in ['valid', 'moved tag', 'non-main ancestor', 'trust mismatch']:
            with self.subTest(scenario=scenario), tempfile.TemporaryDirectory() as tmp, chdir(tmp):
                Path('unsigned-release').mkdir()
                Path('unsigned-release/release-source.json').write_text(json.dumps({'version': 'v1.2.3', 'commit': commit}))
                Path('internal/release').mkdir(parents=True)
                Path('internal/release/trusted-keys.json').write_bytes(b'{}\n')
                output = Path(tmp) / 'output'
                environment = {'GITHUB_REPOSITORY': repository, 'SOURCE_RUN_ID': '123',
                               'GITHUB_OUTPUT': str(output), 'GITHUB_STEP_SUMMARY': str(Path(tmp) / 'summary')}

                def check_output(args, **kwargs):
                    if args[:2] == ['gh', 'api']:
                        return json.dumps(run).encode()
                    if args[:2] == ['git', 'rev-parse']:
                        return ('b' * 40 if scenario == 'moved tag' else commit) + '\n'
                    if args[:2] == ['git', 'show']:
                        return b'wrong' if scenario == 'trust mismatch' else b'{}\n'
                    self.fail(f'Unexpected command: {args}')

                def execute(args, **kwargs):
                    if args[:2] == ['git', 'merge-base'] and scenario == 'non-main ancestor':
                        raise subprocess.CalledProcessError(1, args)
                    self.assertIn(args[:2], [['gh', 'run'], ['git', 'fetch'], ['git', 'merge-base']])

                with mock.patch.dict(os.environ, environment), mock.patch.object(prepare.subprocess, 'check_output', side_effect=check_output), mock.patch.object(prepare.subprocess, 'run', side_effect=execute):
                    if scenario == 'valid':
                        prepare.main()
                        self.assertIn('tag=v1.2.3', output.read_text())
                        self.assertIn(f'commit={commit}', output.read_text())
                    else:
                        with self.assertRaises((ValueError, subprocess.CalledProcessError)):
                            prepare.main()
                        self.assertFalse(output.exists(), 'Rejected builds must not reach the signing handoff')


if __name__ == '__main__':
    unittest.main()
