// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package migration

import (
	"fmt"

	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/juju/errors"
	"github.com/spf13/cobra"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/flag"
	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
)

type PauseOpts struct {
	interactive bool
}

func (c PauseOpts) NonInteractiveFlags() []string {
	return []string{
		flag.ClusterID,
		flag.MigrationID,
	}
}

func (c *PauseOpts) MarkInteractive(cmd *cobra.Command) error {
	for _, fn := range c.NonInteractiveFlags() {
		f := cmd.Flags().Lookup(fn)
		if f != nil && f.Changed {
			c.interactive = false
			break
		}
	}
	if !c.interactive {
		for _, fn := range c.NonInteractiveFlags() {
			if err := cmd.MarkFlagRequired(fn); err != nil {
				return err
			}
		}
	}
	return nil
}

func PauseCmd(h *internal.Helper) *cobra.Command {
	opts := PauseOpts{interactive: true}

	var cmd = &cobra.Command{
		Use:   "pause",
		Short: "Pause a migration",
		Args:  cobra.NoArgs,
		Example: fmt.Sprintf(`  Pause a migration in interactive mode:
  $ %[1]s serverless migration pause

  Pause a migration in non-interactive mode:
  $ %[1]s serverless migration pause -c <cluster-id> --migration-id <migration-id>`, config.CliName),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return opts.MarkInteractive(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := h.Client()
			if err != nil {
				return err
			}
			ctx := cmd.Context()

			var clusterID, migrationID string
			if opts.interactive {
				if !h.IOStreams.CanPrompt {
					return errors.New("The terminal doesn't support interactive mode, please use non-interactive mode")
				}
				project, err := cloud.GetSelectedProject(ctx, h.QueryPageSize, d)
				if err != nil {
					return err
				}
				cluster, err := cloud.GetSelectedCluster(ctx, project.ID, h.QueryPageSize, d)
				if err != nil {
					return err
				}
				clusterID = cluster.ID
				migration, err := cloud.GetSelectedMigration(ctx, clusterID, h.QueryPageSize, d)
				if err != nil {
					return err
				}
				migrationID = migration.ID
			} else {
				var err error
				clusterID, err = cmd.Flags().GetString(flag.ClusterID)
				if err != nil {
					return errors.Trace(err)
				}
				migrationID, err = cmd.Flags().GetString(flag.MigrationID)
				if err != nil {
					return errors.Trace(err)
				}
			}

			if err := d.PauseMigration(ctx, clusterID, migrationID); err != nil {
				return errors.Trace(err)
			}

			fmt.Fprintf(h.IOStreams.Out, "migration %s paused\n", util.SanitizeTerminalText(migrationID))
			return nil
		},
	}

	cmd.Flags().StringP(flag.ClusterID, flag.ClusterIDShort, "", "Cluster ID that owns the migration.")
	cmd.Flags().StringP(flag.MigrationID, flag.MigrationIDShort, "", "ID of the migration to pause.")
	return cmd
}
