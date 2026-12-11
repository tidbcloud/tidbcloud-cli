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
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal/util"
	api "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta2/nextgen"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestDeleteConfirmName(t *testing.T) {
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, tc := range []struct {
			name, instanceName, confirmation, wantError string
			force, lookupError                          bool
			wantGets, wantDeletes                       int
		}{
			{name: "matching name", instanceName: "prod-db", confirmation: "prod-db", wantGets: 1, wantDeletes: 1},
			{name: "wrong name", instanceName: "prod-db", confirmation: "other-db", wantGets: 1, wantError: "name does not match"},
			{name: "case differs", instanceName: "prod-db", confirmation: "Prod-db", wantGets: 1, wantError: "name does not match"},
			{name: "leading space", instanceName: "prod-db", confirmation: " prod-db", wantGets: 1, wantError: "name does not match"},
			{name: "trailing space", instanceName: "prod-db", confirmation: "prod-db ", wantGets: 1, wantError: "name does not match"},
			{name: "yes is not the name", instanceName: "prod-db", confirmation: "yes", wantGets: 1, wantError: "name does not match"},
			{name: "percent and Unicode", instanceName: "prod%s中文", confirmation: "prod%s中文", wantGets: 1, wantDeletes: 1},
			{name: "empty confirmation", instanceName: "prod-db", wantError: "--confirm-name must not be empty"},
			{name: "empty confirmation with force", instanceName: "prod-db", force: true, wantError: "--confirm-name must not be empty"},
			{name: "empty API name", confirmation: "prod-db", wantGets: 1, wantError: "empty instance name"},
			{name: "matching name with force", instanceName: "prod-db", confirmation: "prod-db", force: true, wantGets: 1, wantDeletes: 1},
			{name: "wrong name with force", instanceName: "prod-db", confirmation: "other-db", force: true, wantGets: 1, wantError: "name does not match"},
			{name: "lookup fails", confirmation: "prod-db", lookupError: true, wantGets: 1, wantError: "lookup failed"},
			{name: "sanitized name is not exact", instanceName: "prod\x1b]52;c;secret\adb", confirmation: "proddb", wantGets: 1, wantError: "name does not match"},
		} {
			t.Run(plan.commandName+"/"+tc.name, func(t *testing.T) {
				gets, deletes := 0, 0
				client := &fakeNextGenClient{
					get: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						gets++
						require.Equal(t, "00123", id)
						if tc.lookupError {
							return nil, errors.New("lookup failed")
						}
						return api.NewNextgenv1beta2Tidb(tc.instanceName, "aws-us-west-2", plan.servicePlan), nil
					},
					delete: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						deletes++
						require.Equal(t, "00123", id, "delete the queried ID, never look up or delete by name")
						return nil, nil
					},
				}
				h := helperWithNextGenClient(client)
				h.IOStreams.CanPrompt = false
				command := deleteCmd(h, plan)
				command.SilenceErrors, command.SilenceUsage = true, true
				args := []string{"-c", "00123", "--confirm-name", tc.confirmation}
				if tc.force {
					args = append(args, "--force")
				}
				command.SetArgs(args)
				err := command.Execute()
				if tc.wantError == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, tc.wantError)
					require.NotContains(t, err.Error(), "\x1b]52;")
				}
				require.Equal(t, tc.wantGets, gets)
				require.Equal(t, tc.wantDeletes, deletes)
			})
		}
	}
}

func TestDeleteInteractiveNameConfirmation(t *testing.T) {
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, tc := range []struct {
			name, instanceName, answer string
			promptError                error
			wantDelete                 bool
		}{
			{name: "exact name", instanceName: "prod-db", answer: "prod-db", wantDelete: true},
			{name: "old yes confirmation", instanceName: "prod-db", answer: "yes"},
			{name: "wrong name", instanceName: "prod-db", answer: "other-db"},
			{name: "empty answer", instanceName: "prod-db"},
			{name: "case differs", instanceName: "prod-db", answer: "PROD-DB"},
			{name: "leading space", instanceName: "prod-db", answer: " prod-db"},
			{name: "trailing space", instanceName: "prod-db", answer: "prod-db "},
			{name: "percent and Unicode", instanceName: "prod%s中文", answer: "prod%s中文", wantDelete: true},
			{name: "instance named yes", instanceName: "yes", answer: "yes", wantDelete: true},
			{name: "interrupted", instanceName: "prod-db", promptError: util.InterruptError},
			{name: "read failed", instanceName: "prod-db", promptError: errors.New("input unavailable")},
		} {
			t.Run(plan.commandName+"/"+tc.name, func(t *testing.T) {
				deletes, prompts := 0, 0
				client := &fakeNextGenClient{
					get: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						require.Equal(t, "00123", id)
						return api.NewNextgenv1beta2Tidb(tc.instanceName, "aws-us-west-2", plan.servicePlan), nil
					},
					delete: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						deletes++
						require.Equal(t, "00123", id)
						return nil, nil
					},
				}
				h := helperWithNextGenClient(client)
				h.IOStreams.CanPrompt = true
				command := deleteCmdWithConfirm(h, plan, func(target string) (string, error) {
					prompts++
					require.Equal(t, fmt.Sprintf("%q (ID: 00123, region: aws-us-west-2)", tc.instanceName), target)
					return tc.answer, tc.promptError
				})
				command.SilenceErrors, command.SilenceUsage = true, true
				command.SetArgs([]string{"-c", "00123"})
				err := command.Execute()
				if tc.promptError != nil {
					require.ErrorIs(t, err, tc.promptError)
				} else if !tc.wantDelete {
					require.ErrorContains(t, err, "name does not match")
				} else {
					require.NoError(t, err)
				}
				require.Equal(t, 1, prompts)
				if tc.wantDelete {
					require.Equal(t, 1, deletes)
				} else {
					require.Zero(t, deletes)
				}
			})
		}
	}
}

func TestDeleteConfirmationPromptRendersNameSafely(t *testing.T) {
	client := &fakeNextGenClient{
		get: func(context.Context, string) (*api.Nextgenv1beta2Tidb, error) {
			return api.NewNextgenv1beta2Tidb("prod%s中文", "aws-\x1b]52;c;YXVkaXQ=\aus-west-2", premiumPlan.servicePlan), nil
		},
		delete: func(context.Context, string) (*api.Nextgenv1beta2Tidb, error) {
			t.Fatal("EOF must not allow deletion")
			return nil, nil
		},
	}
	h := helperWithNextGenClient(client)
	h.IOStreams.CanPrompt = true
	command := deleteCmd(h, premiumPlan)
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs([]string{"-c", "00123"})
	out, err := captureEndpointConfirmation(t, command.Execute)
	require.Error(t, err)
	require.Contains(t, out, `"prod%s中文" (ID: 00123, region: aws-us-west-2)`)
	require.Contains(t, out, "Type the instance name to confirm:")
	require.NotContains(t, out, "YXVkaXQ=")
	require.NotContains(t, out, "\x1b]52;")
}

func TestDeleteConfirmNameActionCompatibility(t *testing.T) {
	for _, planName := range []string{"premium", "essential-v2", "essential"} {
		for _, action := range []string{"delete", "--delete"} {
			t.Run(planName+"/"+action, func(t *testing.T) {
				plan := premiumPlan
				if planName != "premium" {
					plan = essentialV2Plan
				}
				deletes := 0
				client := &fakeNextGenClient{
					get: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						require.Equal(t, "00123", id)
						return api.NewNextgenv1beta2Tidb("prod-db", "aws-us-west-2", plan.servicePlan), nil
					},
					delete: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
						deletes++
						require.Equal(t, "00123", id)
						return nil, nil
					},
				}
				root := &cobra.Command{Use: "ticloud", SilenceErrors: true, SilenceUsage: true}
				h := helperWithNextGenClient(client)
				root.AddCommand(PremiumCmd(h), EssentialCmd(h))
				args, err := NormalizeActionArgs(root, []string{planName, action, "-c", "00123", "--confirm-name", "prod-db"})
				require.NoError(t, err)
				root.SetArgs(args)
				require.NoError(t, root.Execute())
				require.Equal(t, 1, deletes)
			})
		}
	}
}
