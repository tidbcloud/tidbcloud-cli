// Copyright 2026 PingCAP, Inc.

// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at

//      http://www.apache.org/licenses/LICENSE-2.0

// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package sqluser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/flag"
)

func TestCreateInputSanitizesAPIPrefix(t *testing.T) {
	for _, prefix := range []string{"prefix\x1b]52;c;YXVkaXQ=\a", "prefix\x1b[2J\r\n", "正常-prefix"} {
		m := initialCreateInputModel(prefix)
		view := m.View()
		require.NotContains(t, view, "\x1b")
		require.NotContains(t, view, "YXVkaXQ=")
		if prefix == "正常-prefix" {
			require.Contains(t, view, prefix)
		}
		m.Inputs[createSQLUserField[flag.User]].SetValue("alice")
		require.Equal(t, "alice", m.Inputs[createSQLUserField[flag.User]].Value())
	}
}
