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

package nextgen

import (
	"fmt"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/flag"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/AlecAivazis/survey/v2"
	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

func deleteCmd(h *internal.Helper, plan planSpec) *cobra.Command {
	return deleteCmdWithConfirm(h, plan, confirmDeleteInstance)
}

func deleteCmdWithConfirm(h *internal.Helper, plan planSpec, confirm func(string) (string, error)) *cobra.Command {
	var force bool
	var confirmName string
	command := &cobra.Command{
		Use:   "delete",
		Short: fmt.Sprintf("Delete a %s instance", plan.displayName),
		Long: fmt.Sprintf("Permanently delete a %s instance. Enter its exact, case-sensitive name to confirm, "+
			"or supply --confirm-name for non-interactive deletion. The name must match the instance fetched by ID.", plan.displayName),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			hasConfirmName := cmd.Flags().Changed("confirm-name")
			if hasConfirmName && confirmName == "" {
				return fmt.Errorf("--confirm-name must not be empty")
			}
			id, err := cmd.Flags().GetString(flag.ClusterID)
			if err != nil {
				return err
			}
			client, err := h.NextGenClient()
			if err != nil {
				return err
			}
			instance, err := client.GetTiDB(cmd.Context(), id)
			if err != nil {
				return err
			}
			if err := plan.validate(instance); err != nil {
				return err
			}

			name := instance.GetDisplayName()
			if (hasConfirmName || !force) && name == "" {
				return fmt.Errorf("the API returned an empty instance name; cannot confirm deletion")
			}
			if !hasConfirmName && !force {
				target := util.SanitizeTerminalText(fmt.Sprintf("%q (ID: %s, region: %s)", instance.GetDisplayName(), id, instance.GetRegionId()))
				if !h.IOStreams.CanPrompt {
					return fmt.Errorf("the terminal doesn't support prompts; verify instance %s and use --confirm-name with its exact name to delete it", target)
				}
				confirmName, err = confirm(target)
				if err != nil {
					return err
				}
			}
			if (hasConfirmName || !force) && confirmName != name {
				return fmt.Errorf("confirmation name does not match the instance name; skipping instance deletion")
			}

			if _, err := client.DeleteTiDB(cmd.Context(), id); err != nil {
				return err
			}
			fmt.Fprintln(h.IOStreams.Out, color.GreenString("Delete request accepted for instance %s", id))
			return nil
		},
	}
	command.Flags().StringP(flag.ClusterID, flag.ClusterIDShort, "", "The ID of the instance to delete.")
	command.Flags().StringVar(&confirmName, "confirm-name", "", "The exact, case-sensitive instance name. Validated against the specified ID, even with --force; skips the interactive prompt.")
	command.Flags().BoolVar(&force, flag.Force, false, "Skip interactive name confirmation. An explicitly supplied --confirm-name is still validated.")
	_ = command.MarkFlagRequired(flag.ClusterID)
	return command
}

func confirmDeleteInstance(target string) (string, error) {
	var answer string
	prompt := &survey.Input{Message: fmt.Sprintf("Permanently delete instance %s? Type the instance name to confirm:", target)}
	if err := survey.AskOne(prompt, &answer); err != nil {
		if err == terminal.InterruptErr {
			return "", util.InterruptError
		}
		return "", err
	}
	return answer, nil
}
