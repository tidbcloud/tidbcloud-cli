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
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/service/github"
	"github.com/tidbcloud/tidbcloud-cli/internal/ui"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/fatih/color"
	"github.com/juju/errors"
	"github.com/spf13/cobra"
)

const releaseDownloadURL = "https://github.com/tidbcloud/tidbcloud-cli/releases/download"

func Cmd(h *internal.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade the CLI to the latest version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			// If is managed by TiUP, we should disable the upgrade command since binpath is different.
			if config.IsUnderTiUP {
				return errors.New("the CLI is managed by TiUP, please upgrade it by `tiup update cloud`")
			}

			// When upgrade CLI, we don't need to check the version again after command executes.
			newRelease, err := github.CheckForUpdate(ctx, false)
			if err != nil {
				return errors.Annotate(err, "failed to check for CLI updates")
			}

			if newRelease == nil {
				fmt.Fprintln(h.IOStreams.Out, "The CLI is already up to date.")
				return nil
			}

			if h.IOStreams.CanPrompt {
				return updateAndSpinnerWait(ctx, h, newRelease)
			} else {
				return updateAndWaitReady(ctx, h, newRelease)
			}
		},
	}

	return cmd
}

func updateAndWaitReady(ctx context.Context, h *internal.Helper, newRelease *github.ReleaseInfo) error {
	fmt.Fprintf(h.IOStreams.Out, "... Upgrading the CLI to version %s\n", util.SanitizeTerminalText(newRelease.Version))
	target, err := downloadAndInstallRelease(ctx, newRelease.Version)
	if err != nil {
		return err
	}
	fmt.Fprintln(h.IOStreams.Out, upgradeSuccessMessage(target))
	return nil
}

func upgradeSuccessMessage(target string) string {
	return fmt.Sprintf("Upgrade successfully! Installed path: %s. Ensure its directory precedes other ticloud installations in PATH.", util.SanitizeTerminalText(target))
}

func updateAndSpinnerWait(ctx context.Context, h *internal.Helper, newRelease *github.ReleaseInfo) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	task := func() tea.Msg {
		res := make(chan tea.Msg, 1)

		go func() {
			target, err := downloadAndInstallRelease(ctx, newRelease.Version)
			if err != nil {
				res <- err
			} else {
				res <- ui.Result(upgradeSuccessMessage(target))
			}
		}()

		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case result := <-res:
				return result
			case <-ctx.Done():
				return util.InterruptError
			case <-ticker.C:
				// continue
			}
		}
	}

	p := tea.NewProgram(ui.InitialSpinnerModel(task, fmt.Sprintf("Upgrading the CLI to version %s", newRelease.Version)))
	model, err := p.Run()
	if err != nil {
		return errors.Trace(err)
	}
	if m, _ := model.(ui.SpinnerModel); m.Interrupted {
		return util.InterruptError
	}
	if m, _ := model.(ui.SpinnerModel); m.Err != nil {
		return m.Err
	} else {
		fmt.Fprintln(h.IOStreams.Out, color.GreenString(util.SanitizeTerminalText(m.Output)))
	}
	return nil
}
