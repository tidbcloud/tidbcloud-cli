#!/usr/bin/env python3
"""Validate one same-repository build run. Treat every downloaded file as data."""
import json
import os
import re
import subprocess
from pathlib import Path


def validate(run, metadata, repository):
    if (run.get('event') != 'push' or run.get('status') != 'completed'
            or run.get('conclusion') != 'success'
            or run.get('path', '').split('@')[0] != '.github/workflows/release.yml'
            or run.get('repository', {}).get('full_name') != repository
            or run.get('head_repository', {}).get('full_name') != repository):
        raise ValueError('Not a successful release push from this repository')
    tag, commit = metadata.get('version', ''), metadata.get('commit', '')
    if (not re.fullmatch(r'v[0-9][0-9A-Za-z.+-]*', tag)
            or not re.fullmatch(r'[0-9a-f]{40}', commit)
            or commit != run.get('head_sha')):
        raise ValueError('Release tag or build commit mismatch')
    return tag, commit


def main():
    repository = os.environ['GITHUB_REPOSITORY']
    run_id = os.environ['SOURCE_RUN_ID']
    if not run_id.isdecimal():
        raise ValueError('Invalid source run ID')
    run = json.loads(subprocess.check_output(
        ['gh', 'api', f'repos/{repository}/actions/runs/{run_id}']))
    # Reject unrelated runs before downloading any artifact.
    validate(run, {'version': 'v0', 'commit': run.get('head_sha')}, repository)
    directory = Path('unsigned-release')
    subprocess.run(['gh', 'run', 'download', run_id, '--repo', repository,
                    '--name', 'unsigned-release', '--dir', str(directory)], check=True)
    metadata_path = directory / 'release-source.json'
    if metadata_path.stat().st_size > 4096:
        raise ValueError('Oversized release source metadata')
    tag, commit = validate(run, json.loads(metadata_path.read_text()), repository)
    if 'nightly' in tag:
        raise ValueError('Nightly snapshots are not signed public releases')
    subprocess.run(['git', 'fetch', 'origin', 'main', f'refs/tags/{tag}:refs/tags/{tag}'], check=True)
    actual = subprocess.check_output(['git', 'rev-parse', f'refs/tags/{tag}^{{commit}}'], text=True).strip()
    if actual != commit:
        raise ValueError('Tag moved after the build')
    subprocess.run(['git', 'merge-base', '--is-ancestor', commit, 'origin/main'], check=True)
    public_keys = subprocess.check_output(['git', 'show', f'{commit}:internal/release/trusted-keys.json'])
    if public_keys != Path('internal/release/trusted-keys.json').read_bytes():
        raise ValueError('Candidate and signing workflow trust stores differ')
    with open(os.environ['GITHUB_OUTPUT'], 'a') as output:
        output.write(f'tag={tag}\ncommit={commit}\nrun_id={run_id}\n')
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as summary:
        summary.write(f'## Pending release signature\nTag: `{tag}`\n\nCommit: `{commit}`\n\n'
                      f'Build: https://github.com/{repository}/actions/runs/{run_id}\n')


if __name__ == '__main__':
    main()
