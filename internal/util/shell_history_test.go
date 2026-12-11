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

package util

import (
	"context"
	"crypto/tls"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	_ "github.com/xo/usql/drivers/mysql"
	"github.com/xo/usql/text"
)

func TestSQLDialogClosesHistoryOnFailure(t *testing.T) {
	for _, dialog := range []struct {
		name string
		call func(context.Context, string, *string) error
	}{
		{"legacy", func(ctx context.Context, host string, password *string) error {
			return ExecuteSqlDialog(ctx, SERVERLESS, "root", host, "4000", password, io.Discard)
		}},
		{"TLS", func(ctx context.Context, host string, password *string) error {
			return ExecuteSqlDialogWithTLS(ctx, "root", host, "4000", password, &tls.Config{MinVersion: tls.VersionTLS12}, 0)
		}},
	} {
		for _, failure := range []string{"invalid address", "invalid address before password prompt", "canceled connection"} {
			t.Run(dialog.name+"/"+failure, func(t *testing.T) {
				history := filepath.Join(t.TempDir(), "sql-history")
				t.Setenv(text.CommandUpper()+"_HISTORY", history)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				host, password := "invalid/host", "test-password"
				pass := &password
				if failure == "invalid address before password prompt" {
					pass = nil
				}
				if failure == "canceled connection" {
					host = "127.0.0.1"
					cancel()
				}
				err := dialog.call(ctx, host, pass)
				if failure == "canceled connection" {
					require.ErrorIs(t, err, context.Canceled)
				} else {
					require.ErrorContains(t, err, "SQL host must be a hostname or IP address without a port")
				}
				requireSQLHistoryClosed(t, history)
			})
		}
	}
}
