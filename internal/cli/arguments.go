package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// RootCommand checks the original argv before Cobra can consume help as a
// value, reject an earlier malformed flag, or overwrite a repeated option.
type RootCommand struct {
	*cobra.Command
	args []string
}

// SetArgs overrides the process arguments, excluding the program name.
func (r *RootCommand) SetArgs(args []string) { r.args = args }

// Execute runs the selected command.
func (r *RootCommand) Execute() error {
	_, err := r.ExecuteC()
	return err
}

// ExecuteContext runs the selected command with ctx.
func (r *RootCommand) ExecuteContext(ctx context.Context) error {
	_, err := r.ExecuteContextC(ctx)
	return err
}

// ExecuteContextC also returns the selected command.
func (r *RootCommand) ExecuteContextC(ctx context.Context) (*cobra.Command, error) {
	r.SetContext(ctx)
	return r.ExecuteC()
}

// ExecuteC resolves help and validates every argument before dispatch.
func (r *RootCommand) ExecuteC() (*cobra.Command, error) {
	args := r.args
	if args == nil {
		args = os.Args[1:]
	}
	r.Command.SetArgs(args)
	// Shells send incomplete words (including an empty last word) to Cobra.
	if len(args) > 0 && (args[0] == cobra.ShellCompRequestCmd || args[0] == cobra.ShellCompNoDescRequestCmd) {
		return r.Command.ExecuteC()
	}

	r.InitDefaultHelpCmd()
	r.InitDefaultCompletionCmd()
	if cmd := helpTarget(r.Command, args); cmd != nil {
		cmd.InitDefaultHelpFlag()
		cmd.InitDefaultVersionFlag()
		return cmd, cmd.Help()
	}
	cmd, rest, _ := r.Find(args)
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultVersionFlag()
	if err := validateArguments(cmd, rest); err != nil {
		return cmd, err
	}
	return r.Command.ExecuteC()
}

func helpTarget(root *cobra.Command, args []string) *cobra.Command {
	if end := slices.Index(args, "--"); end >= 0 {
		args = args[:end]
	}
	if !slices.Contains(args, "--help") && !slices.Contains(args, "-h") {
		return nil
	}

	// Find on the full argv can swallow a command after a malformed flag.
	// Only a flag in scope can consume a word, never another flag.
	cmd := root
	for i := 0; i < len(args); i++ {
		arg := args[i]
		parent := cmd
		if parent.Name() == "help" {
			parent = root
		}
		if strings.HasPrefix(arg, "-") {
			// Cobra also accepts flags before the subcommand that defines them.
			parent.InitDefaultHelpFlag()
			scope, _, _ := parent.Find(args[i:])
			flag := scope.Flag(strings.TrimPrefix(arg, "--"))
			if len(arg) == 2 {
				flag = scope.Flags().ShorthandLookup(arg[1:])
			}
			if flag != nil && flag.NoOptDefVal == "" && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
			}
			continue
		}
		if child, _, err := parent.Find([]string{arg}); err == nil && child != parent {
			cmd = child
		}
	}
	return cmd
}

func validateArguments(cmd *cobra.Command, args []string) error {
	check := func(flag *pflag.Flag, value string) error {
		// Only RTSP paths can be cleared to select a conventional stream.
		if value == "" && flag.Name == "path" {
			switch cmd.Name() {
			case "add", "snap", "clip", "watch":
				return nil
			}
		}
		if strings.TrimSpace(value) == "" {
			return missingValue(flag)
		}
		return nil
	}

	positional := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if positional || !strings.HasPrefix(arg, "-") {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("blank argument: supply a nonblank name or omit the argument")
			}
			continue
		}
		if arg == "--" {
			positional = true
			continue
		}

		// Parse one token without setting flags so we can distinguish --x=-y
		// from --x -y while letting pflag handle shorthands and boolean flags.
		err := cmd.Flags().ParseAll(args[i:i+1], check)
		if missing, ok := errors.AsType[*pflag.ValueRequiredError](err); ok {
			flag := missing.GetFlag()
			i++
			if i == len(args) {
				return missingValue(flag)
			}
			if strings.HasPrefix(args[i], "--") || (flag.Value.Type() == "string" && strings.HasPrefix(args[i], "-")) {
				return fmt.Errorf("--%[1]s needs a value. Use --%[1]s=value for a leading dash or put positional names after --", flag.Name)
			}
			err = check(flag, args[i])
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func missingValue(flag *pflag.Flag) error {
	if flag.Name == "config" {
		return fmt.Errorf("--config needs a value. Supply a file path or omit --config to use the default config")
	}
	return fmt.Errorf("--%[1]s needs a value. Supply a nonblank value with --%[1]s=value", flag.Name)
}
