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

version="1.0.0-beta.11"
# Only administrator-reviewed hashes belong here. An empty table fails closed.
bootstrap_checksums='
# BEGIN BOOTSTRAP CHECKSUMS
# END BOOTSTRAP CHECKSUMS
'
if [ -n "$TICLOUD_VERSION" ]; then
    version=${TICLOUD_VERSION#v}
fi
case "$version" in
    ''|[!0-9]*|*[!0-9A-Za-z.+-]*) echo "Invalid release version." >&2; exit 1 ;;
esac

release_repo='https://github.com/tidbcloud/tidbcloud-cli/releases/download'
repo=$release_repo
if [ -n "$TICLOUD_MIRRORS" ]; then
    repo=${TICLOUD_MIRRORS%/}
    case "$repo" in
        https://?*) ;;
        *) echo "TICLOUD_MIRRORS must use HTTPS." >&2; exit 1 ;;
    esac
    mirror_host=${repo#https://}
    mirror_host=${mirror_host%%/*}
    case "$mirror_host" in
        ''|*@*) echo "TICLOUD_MIRRORS must have a host without credentials." >&2; exit 1 ;;
    esac
    case "$repo" in
        *'?'*|*'#'*|*'\'*|*[[:space:]]*)
            echo "TICLOUD_MIRRORS must not contain a query, fragment, backslash, or whitespace." >&2
            exit 1
            ;;
    esac
fi

case $(uname -s) in
    Linux|linux) os=linux ;;
    Darwin|darwin) os=darwin ;;
    *) os= ;;
esac

if [ -z "$os" ]; then
    echo "OS $(uname -s) not supported." >&2
    exit 1
fi

case $(uname -m) in
    amd64|x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) arch= ;;
esac

if [ -z "$arch" ]; then
    echo "Architecture  $(uname -m) not supported." >&2
    exit 1
fi

if [ -z "$TICLOUD_HOME" ]; then
    TICLOUD_HOME=$HOME/.ticloud
fi
bin_dir=$TICLOUD_HOME/bin

install_binary() (
    tmp_dir=$(mktemp -d) || exit 1
    trap 'rm -rf "$tmp_dir"' 0
    trap 'exit 1' HUP INT TERM
    chmod 700 "$tmp_dir" || exit 1
    installer="ticloud-installer_${version}_${os}_$arch"

    expected_checksum=$(printf '%s\n' "$bootstrap_checksums" | awk -v name="$installer" '
        $2 == name || $2 == "*" name { if (NF != 2) exit 1; checksum = tolower($1); matches++ }
        END { if (matches != 1) exit 1; print checksum }
    ') || {
        echo "Expected exactly one trusted bootstrap checksum for $installer." >&2
        exit 1
    }
    case "$expected_checksum" in
        ''|*[!0-9a-f]*) echo "Invalid trusted bootstrap checksum." >&2; exit 1 ;;
    esac
    if [ "${#expected_checksum}" -ne 64 ]; then
        echo "Invalid trusted bootstrap checksum." >&2
        exit 1
    fi

    # Bound helper downloads even on curl versions whose size check needs a
    # Content-Length. POSIX shells count this finite limit in file blocks.
    (
        ulimit -f 131072 || exit 1
        curl -q --proto '=https' --proto-redir '=https' --connect-timeout 5 --max-time 15 \
            --max-filesize 67108864 -fsSL "$release_repo/v${version}/$installer" -o "$tmp_dir/$installer"
    ) || exit 1

    if command -v sha256sum >/dev/null; then
        actual_checksum=$(sha256sum "$tmp_dir/$installer") || exit 1
    else
        actual_checksum=$(shasum -a 256 "$tmp_dir/$installer") || exit 1
    fi
    actual_checksum=${actual_checksum%% *}
    if [ "$actual_checksum" != "$expected_checksum" ]; then
        echo "Bootstrap checksum verification failed for $installer." >&2
        exit 1
    fi

    chmod 700 "$tmp_dir/$installer" || exit 1
    TICLOUD_HOME="$TICLOUD_HOME" TICLOUD_MIRRORS="$TICLOUD_MIRRORS" \
        "$tmp_dir/$installer" --version "$version" --parent-pid "$$" || exit 1
)

check_depends() {
    pass=0
    for dependency in curl awk mktemp chmod rm; do
        command -v "$dependency" >/dev/null || {
            echo "Dependency check failed: please install '$dependency' before proceeding."
            pass=1
        }
    done
    if ! command -v sha256sum >/dev/null && ! command -v shasum >/dev/null; then
        echo "Dependency check failed: please install 'sha256sum' or 'shasum' before proceeding."
        pass=1
    fi
    return $pass
}

if ! check_depends; then
    exit 1
fi

if ! install_binary; then
    echo "Failed to install signed ticloud release."
    exit 1
fi

bold=$(tput bold 2>/dev/null)
sgr0=$(tput sgr0 2>/dev/null)

# Refrence: https://stackoverflow.com/questions/14637979/how-to-permanently-set-path-on-linux-unix
shell=$(echo $SHELL | awk 'BEGIN {FS="/";} { print $NF }')
echo "Detected shell: ${bold}$shell${sgr0}"
if [ -f "${HOME}/.${shell}_profile" ]; then
    PROFILE=${HOME}/.${shell}_profile
elif [ -f "${HOME}/.${shell}_login" ]; then
    PROFILE=${HOME}/.${shell}_login
elif [ -f "${HOME}/.${shell}rc" ]; then
    PROFILE=${HOME}/.${shell}rc
else
    PROFILE=${HOME}/.profile
fi
echo "Shell profile:  ${bold}$PROFILE${sgr0}"

case :$PATH: in
    *:$bin_dir:*) : "PATH already contains $bin_dir" ;;
    *) printf '\nexport PATH=%s:$PATH\n' "$bin_dir" >> "$PROFILE"
        echo "$PROFILE has been modified to add ticloud to PATH"
        echo "open a new terminal or ${bold}source ${PROFILE}${sgr0} to use it"
        ;;
esac

echo "Installed path: ${bold}$bin_dir/ticloud${sgr0}"
echo "==============================================="
echo "Have a try:     ${bold}ticloud${sgr0}"
echo "==============================================="
