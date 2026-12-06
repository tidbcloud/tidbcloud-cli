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

package ui

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSelectionSanitizesChoicesWithoutChangingSelectedResource(t *testing.T) {
	const unsafe = "cluster-\x1b]8;;https://evil.example/\a-name\r\n"
	model, err := InitialSelectModel([]interface{}{unsafe, "正常名称"}, "Choose\x1b[2K a cluster")
	require.NoError(t, err)
	for _, selected := range []int{-1, 0} {
		model.Selected = selected
		view := model.View()
		require.NotContains(t, view, "https://evil.example")
		require.NotContains(t, view, "\x1b[2K")
		require.Contains(t, view, "cluster--name")
		require.Contains(t, view, "Choose a cluster")
	}
	require.Equal(t, unsafe, model.GetSelectedItem())
	require.Equal(t, unsafe, model.Choices[0])
}

func TestSpinnerSanitizesServerHint(t *testing.T) {
	model := InitialSpinnerModel(nil, "Waiting\x1b]52;c;YXVkaXQ=\a for cluster")
	require.NotContains(t, model.View(), "YXVkaXQ=")
	require.Contains(t, model.View(), "Waiting for cluster")
}
