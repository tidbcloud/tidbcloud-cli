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
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func TestUpgradeRequiresConfiguredTrust(t *testing.T) {
	_, err := downloadAndInstallRelease(context.Background(), "latest")
	require.ErrorContains(t, err, "invalid release version")
	// A build without a configured trust root must never fall back to a shell script.
	keys, err := release.TrustedKeys()
	require.NoError(t, err)
	if len(keys) == 0 {
		_, err := downloadAndInstallRelease(context.Background(), "v1.2.3")
		require.ErrorContains(t, err, "release signing is not configured")
	}
}
