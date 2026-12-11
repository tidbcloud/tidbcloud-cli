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

//go:build !windows

package util

import (
	"os"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func requireSQLHistoryClosed(t *testing.T, history string) {
	t.Helper()
	var expected syscall.Stat_t
	require.NoError(t, syscall.Stat(history, &expected), "exercise a real history file")
	// Unix permits unlinking an open file, so inspect its live descriptors.
	descriptors, err := os.ReadDir("/dev/fd")
	require.NoError(t, err)
	for _, descriptor := range descriptors {
		fd, err := strconv.Atoi(descriptor.Name())
		require.NoError(t, err)
		var actual syscall.Stat_t
		if syscall.Fstat(fd, &actual) == nil {
			require.False(t, expected.Dev == actual.Dev && expected.Ino == actual.Ino,
				"SQL dialog left history descriptor %d open", fd)
		}
	}
}
