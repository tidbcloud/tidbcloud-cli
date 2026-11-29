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

package output

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/rodaine/table"
	"github.com/stretchr/testify/require"
)

func TestHumanTableSanitizesServerTextWithoutChangingRows(t *testing.T) {
	const unsafe = "cluster-\x1b]52;c;YXVkaXQ=\a-name\r\n"
	var out bytes.Buffer
	original := table.DefaultWriter
	table.DefaultWriter = &out
	t.Cleanup(func() { table.DefaultWriter = original })
	rows := []Row{{unsafe, "正常名称"}}
	require.NoError(t, PrintHumanTable(&out, []Column{"DisplayName", "Region"}, rows))
	require.NotContains(t, out.String(), "\x1b]52")
	require.NotContains(t, out.String(), "YXVkaXQ=")
	require.Contains(t, out.String(), "cluster--name")
	require.Contains(t, out.String(), "正常名称")
	require.Equal(t, unsafe, rows[0][0])
}

func TestJSONPreservesServerTextAsEscapedData(t *testing.T) {
	original := map[string]string{"displayName": "cluster-\x1b]52;c;YXVkaXQ=\a-name"}
	var out bytes.Buffer
	require.NoError(t, PrintJson(&out, original))
	require.NotContains(t, out.String(), "\x1b")
	var decoded map[string]string
	require.NoError(t, json.Unmarshal(out.Bytes(), &decoded))
	require.Equal(t, original, decoded)
}
