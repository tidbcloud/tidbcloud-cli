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

package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/flag"
	"github.com/tidbcloud/tidbcloud-cli/internal/prop"
	"github.com/tidbcloud/tidbcloud-cli/internal/telemetry"
	"github.com/tidbcloud/tidbcloud-cli/internal/ui"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/fatih/color"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/juju/errors"
	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
)

type createConfigField int

const (
	profileNameIdx createConfigField = iota
	publicKeyIdx
	privateKeyIdx
)

type CreateOpts struct {
	interactive bool
}

func (c CreateOpts) NonInteractiveFlags() []string {
	return []string{
		flag.ProfileName,
	}
}

func CreateCmd(h *internal.Helper) *cobra.Command {
	var privateKeyStdin bool
	opts := CreateOpts{
		interactive: true,
	}

	var createCmd = &cobra.Command{
		Use:         "create",
		Short:       "Configure a user profile to store settings",
		Long:        "Configure a user profile to store settings, where profile names are case-insensitive and do not contain periods.",
		Annotations: make(map[string]string),
		Args:        cobra.NoArgs,
		Example: fmt.Sprintf(`  To configure a new user profile in interactive mode:
  $ %[1]s config create

  To configure a new user profile in non-interactive mode:
  $ %[1]s config create --profile-name <profile-name>

  To configure a new user profile in non-interactive mode with API keys read from a protected private key file:
  $ %[1]s config create --profile-name <profile-name> --public-key <public-key> --private-key-stdin < /path/to/private-key-file`, config.CliName),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			flags := opts.NonInteractiveFlags()
			if privateKeyStdin {
				profile, err := cmd.Flags().GetString(flag.ProfileName)
				if err != nil {
					return err
				}
				if profile == "" {
					return fmt.Errorf("required flag(s) %q not set", flag.ProfileName)
				}
				opts.interactive = false
			}
			for _, fn := range flags {
				f := cmd.Flags().Lookup(fn)
				if f != nil && f.Changed {
					opts.interactive = false
				}
			}

			// mark required flags in non-interactive mode
			if !opts.interactive {
				for _, fn := range flags {
					err := cmd.MarkFlagRequired(fn)
					if err != nil {
						return errors.Trace(err)
					}
				}
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(h.IOStreams.Out, color.GreenString(
				"Check the https://docs.pingcap.com/tidbcloud/api/v1beta#section/Authentication/API-Key-Management for more information about how to create API keys. "+
					"Or use `"+config.CliName+" auth login` to authenticate with your TiDB Cloud account.",
			))

			var profileName string
			var publicKey string
			var privateKey string
			if opts.interactive {
				cmd.Annotations[telemetry.InteractiveMode] = "true"

				if !h.IOStreams.CanPrompt {
					return errors.New("The terminal doesn't support interactive mode, please use non-interactive mode")
				}

				p := tea.NewProgram(initialCreationInputModel())
				inputModel, err := p.Run()
				if err != nil {
					return errors.Trace(err)
				}
				if inputModel.(ui.TextInputModel).Interrupted {
					return util.InterruptError
				}

				inputs := inputModel.(ui.TextInputModel).Inputs
				profileName = inputs[profileNameIdx].Value()
				if len(profileName) == 0 {
					return errors.New("profile name is required")
				}
				publicKey = inputs[publicKeyIdx].Value()
				privateKey = inputs[privateKeyIdx].Value()
			} else {
				pName, err := cmd.Flags().GetString(flag.ProfileName)
				if err != nil {
					return errors.Trace(err)
				}
				profileName = pName

				pKey, err := cmd.Flags().GetString(flag.PublicKey)
				if err != nil {
					return errors.Trace(err)
				}
				publicKey = pKey

				priKey, err := cmd.Flags().GetString(flag.PrivateKey)
				if err != nil {
					return errors.Trace(err)
				}
				privateKey = priKey
				if privateKeyStdin {
					privateKey, err = util.ReadSecretStdin(cmd.InOrStdin())
					if err != nil {
						return err
					}
					if privateKey == "" {
						return fmt.Errorf("private key from stdin must not be empty")
					}
				}
			}

			if strings.Contains(profileName, `.`) {
				return fmt.Errorf("profile name cannot contain periods")
			}
			if strings.Contains(profileName, "\"") && strings.Contains(profileName, "'") {
				return fmt.Errorf("profile name cannot contain both single and double quotes")
			}

			// viper treats all key names as case-insensitive see https://github.com/spf13/viper#does-viper-support-case-sensitive-keys
			// and lowercases all keys  https://github.com/spf13/viper/blob/d9cca5ef33035202efb1586825bdbb15ff9ec3ba/viper.go#L1303
			profileName = strings.ToLower(profileName)
			profiles, err := config.GetAllProfiles()
			if err != nil {
				return errors.Trace(err)
			}
			if slices.Contains(profiles, profileName) {
				return fmt.Errorf("profile %s already exists, use `config set` to modify", profileName)
			}

			err = config.UpdateConfig(func(tree *toml.Tree) {
				tree.SetPath([]string{profileName, prop.PublicKey}, publicKey)
				tree.SetPath([]string{profileName, prop.PrivateKey}, privateKey)
				tree.Set(prop.CurProfile, profileName)
			})
			if err != nil {
				return errors.Trace(err)
			}

			fgGreen := color.New(color.FgGreen).SprintFunc()
			hiGreen := color.New(color.FgHiCyan).SprintFunc()
			fmt.Fprintf(h.IOStreams.Out, "%s %s\n", fgGreen("Current profile has been changed to"), hiGreen(util.SanitizeTerminalText(profileName)))
			return nil
		},
	}

	createCmd.Flags().String(flag.ProfileName, "", "The name of the profile, must not contain periods.")
	createCmd.Flags().String(flag.PublicKey, "", "The public key of the TiDB Cloud API. (optional)")
	createCmd.Flags().String(flag.PrivateKey, "", "The private key of the TiDB Cloud API. (optional) Command-line values can be exposed in process arguments and shell history; prefer --private-key-stdin or hidden interactive input.")
	createCmd.Flags().BoolVar(&privateKeyStdin, flag.PrivateKeyStdin, false, "Read the API private key from stdin (pipe or file, up to 1 MiB); removes one trailing LF or CRLF. Requires --profile-name. Mutually exclusive with --private-key.")
	createCmd.MarkFlagsMutuallyExclusive(flag.PrivateKey, flag.PrivateKeyStdin)
	return createCmd
}

func initialCreationInputModel() ui.TextInputModel {
	m := ui.TextInputModel{
		Inputs: make([]textinput.Model, 3),
	}

	var t textinput.Model
	for i := range m.Inputs {
		t = textinput.New()
		t.Cursor.Style = config.CursorStyle
		t.CharLimit = 64
		f := createConfigField(i)

		switch f {
		case profileNameIdx:
			t.Placeholder = "Profile Name"
			t.Focus()
			t.PromptStyle = config.FocusedStyle
			t.TextStyle = config.FocusedStyle
			t.Placeholder = "Profile Name must not contain periods"
			t.Validate = func(value string) error {
				if strings.Contains(value, `.`) {
					return fmt.Errorf("profile name cannot contain periods")
				}
				return nil
			}
		case publicKeyIdx:
			t.Placeholder = "Public Key (optional)"
			t.CharLimit = 128
		case privateKeyIdx:
			t.Placeholder = "Private Key (optional)"
			t.EchoMode = textinput.EchoPassword
			t.EchoCharacter = '•'
			t.CharLimit = 128
		}

		m.Inputs[i] = t
	}

	return m
}
