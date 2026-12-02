// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package upgrade

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal/installer"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func downloadAndInstallRelease(ctx context.Context, v string) (string, error) {
	tag, err := release.NormalizeVersion(v)
	if err != nil {
		return "", err
	}
	keys, err := release.TrustedKeys()
	if err != nil {
		return "", err
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("release signing is not configured; install a trusted CLI distribution")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "", fmt.Errorf("automatic upgrade is supported on Linux and macOS; install this platform's signed package manually")
	}
	target, err := installer.InstallationPath()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	u := installer.Installer{Client: &http.Client{Timeout: 2 * time.Minute}, BaseURL: releaseDownloadURL, Keys: keys, GOOS: runtime.GOOS, Arch: runtime.GOARCH}
	if err := u.Install(ctx, tag, target); err != nil {
		return "", err
	}
	return target, nil
}
