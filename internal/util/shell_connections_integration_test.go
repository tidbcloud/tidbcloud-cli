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
	"crypto/x509"
	"database/sql"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/gohxs/readline"
	"github.com/stretchr/testify/require"
	"github.com/xo/usql/env"
	"github.com/xo/usql/text"
)

// Use only an isolated localhost fixture, never a Cloud database.
func TestSQLDialogClosesConnections(t *testing.T) {
	address := os.Getenv("TICLOUD_TEST_MYSQL_ADDR")
	if address == "" {
		t.Skip("set TICLOUD_TEST_MYSQL_ADDR and TICLOUD_TEST_MYSQL_CA for local SQL integration")
	}
	host, port, err := net.SplitHostPort(address)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	ca, err := os.ReadFile(os.Getenv("TICLOUD_TEST_MYSQL_CA"))
	require.NoError(t, err)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(ca))
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host}
	require.NoError(t, mysql.RegisterTLSConfig("ticloud-cleanup-test", tlsConfig))
	t.Cleanup(func() { mysql.DeregisterTLSConfig("ticloud-cleanup-test") })
	user := os.Getenv("TICLOUD_TEST_MYSQL_USER")
	if user == "" {
		user = "root"
	}
	password := os.Getenv("TICLOUD_TEST_MYSQL_PASSWORD")
	config := mysql.NewConfig()
	config.User = user
	config.Passwd = password
	config.Net = "tcp"
	config.Addr = address
	config.TLSConfig = "ticloud-cleanup-test"
	monitor, err := sql.Open("mysql", config.FormatDSN())
	require.NoError(t, err)
	defer monitor.Close()
	monitor.SetMaxOpenConns(1)
	require.NoError(t, monitor.Ping())
	connections := func() int {
		var key string
		var count int
		require.NoError(t, monitor.QueryRow("SHOW GLOBAL STATUS LIKE 'Threads_connected'").Scan(&key, &count))
		return count
	}
	baseline := connections()
	database := fmt.Sprintf("ticloud_cleanup_%d", time.Now().UnixNano())
	_, err = monitor.Exec("CREATE DATABASE " + database)
	require.NoError(t, err)
	defer func() { _, _ = monitor.Exec("DROP DATABASE " + database) }()
	_, err = monitor.Exec("CREATE TABLE " + database + ".probe (id INT)")
	require.NoError(t, err)
	oldPrompt := env.Get("PROMPT1")
	t.Cleanup(func() { _ = env.Set("PROMPT1", oldPrompt) })
	for _, wrapper := range []string{"legacy", "TLS"} {
		for _, exit := range []string{"EOF", "quit", "transaction EOF", "transaction quit"} {
			t.Run(wrapper+"/"+exit, func(t *testing.T) {
				input, err := os.CreateTemp(t.TempDir(), "input")
				require.NoError(t, err)
				defer input.Close()
				query := "SELECT 42;\n"
				if exit == "transaction EOF" || exit == "transaction quit" {
					query = "\\begin\nINSERT INTO " + database + ".probe VALUES (1);\n"
				}
				if exit == "quit" || exit == "transaction quit" {
					query += "\\q\n"
				}
				_, err = input.WriteString("SELECT CONCAT('CLEANUP_CONNECTION_',CONNECTION_ID());\n" + query)
				require.NoError(t, err)
				_, err = input.Seek(0, 0)
				require.NoError(t, err)
				output, err := os.CreateTemp(t.TempDir(), "output")
				require.NoError(t, err)
				defer output.Close()
				oldIn, oldOut := os.Stdin, os.Stdout
				os.Stdin, os.Stdout = input, output
				defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
				oldReadIn, oldReadOut, oldReadErr := readline.Stdin, readline.Stdout, readline.Stderr
				readline.Stdin, readline.Stdout, readline.Stderr = input, output, output
				defer func() { readline.Stdin, readline.Stdout, readline.Stderr = oldReadIn, oldReadOut, oldReadErr }()
				history := filepath.Join(t.TempDir(), "history")
				t.Setenv(text.CommandUpper()+"_HISTORY", history)
				// A failing regression cleans up only the exact session that returned this marker.
				defer func() {
					data, _ := os.ReadFile(output.Name())
					for _, match := range regexp.MustCompile(`CLEANUP_CONNECTION_([0-9]+)`).FindAllSubmatch(data, -1) {
						_, _ = monitor.Exec("KILL CONNECTION " + string(match[1]))
					}
				}()

				if wrapper == "legacy" {
					err = ExecuteSqlDialog(context.Background(), DEDICATED, user, host, port, &password, io.Discard)
				} else {
					err = ExecuteSqlDialogWithTLS(context.Background(), user, host, port, &password, tlsConfig, 0)
				}
				require.NoError(t, err)
				data, readErr := os.ReadFile(output.Name())
				require.NoError(t, readErr)
				require.Contains(t, string(data), "CLEANUP_CONNECTION_", "exercise a real SQL session")
				require.Eventually(t, func() bool { return connections() == baseline }, 2*time.Second, 20*time.Millisecond, "SQL dialog left a database connection open")
				var count int
				require.NoError(t, monitor.QueryRow("SELECT COUNT(*) FROM "+database+".probe").Scan(&count))
				require.Zero(t, count, "unfinished transactions must be rolled back on exit")
				requireSQLHistoryClosed(t, history)
			})
		}
	}
}
