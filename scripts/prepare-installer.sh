#!/bin/sh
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

set -eu

if [ "$#" -ne 2 ] && [ "$#" -ne 3 ]; then
    echo "Usage: $0 <version> <output> [bootstrap-artifact-directory]" >&2
    exit 1
fi

version=${1#v}
case "$version" in
    ''|[!0-9]*|*[!0-9A-Za-z.+-]*) echo "Invalid release version: $version" >&2; exit 1 ;;
esac
output=$2
mkdir -p "$(dirname "$output")"
temporary=$(mktemp "$output.XXXXXX")
hashes=
trap 'rm -f "$temporary"; if [ -n "$hashes" ]; then rm -f "$hashes"; fi' 0
trap 'exit 1' HUP INT TERM

if [ "$#" -eq 3 ]; then
    hashes=$(mktemp "$output.hashes.XXXXXX")
    case "$3" in
        /*) artifacts=$3 ;;
        *) artifacts=./$3 ;;
    esac
    for platform in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
        name="ticloud-installer_${version}_$platform"
        file="$artifacts/$name"
        if [ ! -f "$file" ] || [ ! -s "$file" ] || [ -L "$file" ]; then
            echo "Bootstrap artifact must be a nonempty regular file: $name" >&2
            exit 1
        fi
        if command -v sha256sum >/dev/null; then
            checksum=$(sha256sum "$file")
        else
            checksum=$(shasum -a 256 "$file")
        fi
        checksum=${checksum%% *}
        printf '%s  %s\n' "$checksum" "$name" >> "$hashes"
    done
fi

awk -v version="$version" -v hashes="$hashes" -v quote="'" '
    BEGIN {
        if (hashes != "") {
            while ((getline line < hashes) > 0) {
                split(line, fields)
                replacement[fields[2]] = 1
                additions[++count] = line
            }
            close(hashes)
        }
    }
    /^version="[^"]*"$/ { $0 = "version=\"" version "\""; matches++ }
    $0 == "bootstrap_checksums=" quote { assignments++; quoted = 1 }
    $0 == "# BEGIN BOOTSTRAP CHECKSUMS" {
        if (!quoted || inside) bad = 1
        starts++; inside = 1; print; next
    }
    $0 == "# END BOOTSTRAP CHECKSUMS" {
        if (!inside) bad = 1
        for (i = 1; i <= count; i++) print additions[i]
        ends++; inside = 0; print; next
    }
    $0 == quote { if (inside) bad = 1; quoted = 0 }
    inside && ($2 in replacement) { next }
    { print }
    END {
        if (matches != 1 || bad || quoted || inside) exit 1
        if (hashes != "" || assignments || starts || ends) {
            if (assignments != 1 || starts != 1 || ends != 1) exit 1
        }
    }
' install.sh > "$temporary"
mv "$temporary" "$output"
