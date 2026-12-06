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

if [ "$#" -ne 1 ]; then
    echo "Invalid release version: expected one tag or version" >&2
    exit 1
fi
version=${1#v}
case "$version" in
    ''|[!0-9]*|*[!0-9A-Za-z.+-]*) echo "Invalid release version" >&2; exit 1 ;;
esac

mkdir -p .make/bootstrap
for os in linux darwin; do
    for arch in amd64 arm64; do
        CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags '-s -w' \
            -o ".make/bootstrap/ticloud-installer_${version}_${os}_${arch}" ./cmd/ticloud-installer
    done
done
