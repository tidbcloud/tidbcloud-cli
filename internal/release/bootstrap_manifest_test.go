// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildManifestRequiresBootstrapAssets(t *testing.T) {
	dir := t.TempDir()
	for _, target := range Targets {
		require.NoError(t, os.WriteFile(filepath.Join(dir, ArchiveName("v1.2.3", target.OS, target.Arch)), []byte("archive"), 0600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte("installer"), 0600))
	_, err := BuildManifest(dir, "v1.2.3", strings.Repeat("a", 40), "test")
	require.Error(t, err, "a release without authenticated bootstrap installers must not be signable")
}
