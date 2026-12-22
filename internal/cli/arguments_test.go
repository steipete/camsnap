package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/steipete/camsnap/internal/config"
)

func TestBlankSelectorStopsBeforeDeviceLookup(t *testing.T) {
	defaultCamera, resolveDevice := nativeDefaultCamera, ptzResolveDevice
	t.Cleanup(func() { nativeDefaultCamera, ptzResolveDevice = defaultCamera, resolveDevice })
	nativeDefaultCamera = func() (localDevice, bool, error) {
		t.Error("attempted default camera lookup")
		return localDevice{}, false, nil
	}
	ptzResolveDevice = func(string) (localDevice, error) {
		t.Error("attempted PTZ device lookup")
		return localDevice{}, os.ErrNotExist
	}

	for _, args := range [][]string{
		{"snap", "--device", ""},
		{"snap", "--camera="},
		{"snap", ""},
		{"--config", "", "ptz", "home"},
		{"ptz", "--device=", "home"},
		{"ptz", "home", "--device", ""},
	} {
		root := NewRootCommand("test")
		root.SetArgs(args)
		if err := root.Execute(); err == nil {
			t.Errorf("%q succeeded", args)
		}
	}
}

func TestAddPreservesConfigOnBlankOverrideOrHelp(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		help bool
	}{
		{"blank config", []string{"add", "--name", "demo", "--host", "example.invalid", "--user", "test", "--pass", "test", "--config", ""}, false},
		{"help as username", []string{"add", "--name", "demo", "--host", "demo.invalid", "--user", "--help"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			path, err := config.DefaultConfigPath()
			if err != nil {
				t.Fatal(err)
			}
			if err := config.Save(path, config.Config{Cameras: []config.Camera{{Name: "demo", Host: "original.invalid"}}}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			root := NewRootCommand("test")
			root.SetOut(&out)
			root.SetArgs(tc.args)
			err = root.Execute()
			if tc.help {
				if err != nil || !strings.Contains(out.String(), "camsnap add [flags]") {
					t.Errorf("expected add help, got %q, %v", out.String(), err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "--config") {
				t.Errorf("expected --config error, got %v", err)
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
				t.Errorf("camera config changed or unreadable: %v", err)
			}
		})
	}
}

func TestAddPreservesDashLeadingValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", path, "add", "--name", "- porch", "--host", "example.invalid",
		"--user", "-name", "--pass", "-secret1"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cam, ok := config.FindCamera(cfg, "- porch")
	if !ok || cam.Username != "-name" || cam.Password != "-secret1" {
		t.Fatal("dash-leading name or credentials changed on save")
	}
}

func TestHelpRouting(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"doctor", "--rtsp-auth", "--help"}, "doctor"},
		{[]string{"doctor", "--rtsp-transport", "-h"}, "doctor"},
		{[]string{"--config", "--help", "ptz", "home"}, "ptz home"},
		{[]string{"--help", "ptz", "move", "--pan", "bad"}, "ptz move"},
		{[]string{"ptz", "-h", "status"}, "ptz status"},
		{[]string{"ptz", "--device", "home", "goto", "--pan", "--help"}, "ptz goto"},
		{[]string{"ptz", "--device", "--config", "./cameras.yaml", "home", "--help"}, "ptz home"},
		{[]string{"--unknown", "ptz", "--json", "status", "-h"}, "ptz status"},
		{[]string{"--config", "doctor", "ptz", "home", "--help"}, "ptz home"},
		{[]string{"--device", "snap", "ptz", "status", "-h"}, "ptz status"},
		{[]string{"ptz", "--pan", "status", "--help"}, "ptz status"},
		{[]string{"--name", "ptz", "home", "--help"}, "ptz home"},
		{[]string{"help", "ptz", "home"}, "ptz home"},
		{[]string{"help", "ptz", "home", "-h"}, "ptz home"},
	} {
		var out bytes.Buffer
		root := NewRootCommand("test")
		root.SetOut(&out)
		root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() != "help" {
				t.Fatalf("%q reached %s", tc.args, cmd.CommandPath())
			}
			return nil
		}
		root.SetArgs(tc.args)
		if err := root.ExecuteContext(context.Background()); err != nil || !strings.Contains(out.String(), "camsnap "+tc.want+" [flags]") {
			t.Errorf("%q: got %q, %v, want %s help", tc.args, out.String(), err, tc.want)
		}
	}
}

func TestLiteralHelpAndEmptyRTSPPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", path, "add", "--name=--help", "--host", "example.invalid", "--path", "token"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	dir, recorded := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", dir)
	root = NewRootCommand("test")
	root.SetArgs([]string{"snap", "--config", path, "--out", filepath.Join(dir, "image.jpg"), "--path", "", "--stream", "stream2", "--", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	assertArgsContainSequence(t, readRecordedArgs(t, recorded), "-i", "rtsp://example.invalid:554/stream2")
}

func TestArgumentRegistry(t *testing.T) {
	registry := NewRootCommand("test")
	registry.InitDefaultHelpCmd()
	registry.InitDefaultCompletionCmd()
	var commands, options, values, cases int
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		commands++
		cmd.InitDefaultHelpFlag()
		cmd.InitDefaultVersionFlag()
		path := strings.Fields(cmd.CommandPath())[1:]
		check := func(want string, tail ...string) {
			cases++
			args := slices.Concat(path, tail)
			root := NewRootCommand("test")
			root.PersistentPreRunE = func(*cobra.Command, []string) error {
				return errors.New("reached pre-run")
			}
			var helped string
			root.SetHelpFunc(func(c *cobra.Command, _ []string) { helped = c.CommandPath() })
			root.SetArgs(args)
			err := root.Execute()
			if want == "help" {
				if err != nil || helped != cmd.CommandPath() {
					t.Errorf("%q: got help for %q, %v, want %s", args, helped, err, cmd.CommandPath())
				}
			} else if err == nil || !strings.Contains(err.Error(), want) || helped != "" {
				t.Errorf("%q: got help for %q, %v, want error containing %q", args, helped, err, want)
			}
		}
		// Check token boundaries before pflag converts numbers and durations.
		accept := func(args ...string) {
			cases++
			if err := validateArguments(cmd, args); err != nil {
				t.Errorf("%s rejected %q: %v", cmd.CommandPath(), args, err)
			}
		}
		check("blank argument", "")
		check("blank argument", " \t")
		check("blank argument", "--", " \t")
		check("help", "target", "--help")
		var names []string
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			names = append(names, "--"+f.Name)
			if f.Shorthand != "" {
				names = append(names, "-"+f.Shorthand)
			}
		})
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			options++
			flag := "--" + f.Name
			check("help", flag, "--help")
			check("help", flag, "-h")
			check("help", flag+"=", "--help")
			want := flag + " needs a value"
			empty := want
			if f.Name == "path" {
				empty = "reached pre-run"
			}
			check(want, flag+"= \t")
			check(empty, flag+"=")
			if f.NoOptDefVal == "" {
				values++
				check(want, flag)
				check(want, flag, " \t")
				check(want, flag+"= ", flag+"=1")
				check(want, flag, "--")
				check(empty, flag, "")
				check(want, flag, "--unknown-flag")
				check(want, flag, "--jsn=1")
				for _, value := range []string{"-1.5", "-1001234567", "- first item", "-foo bar", "-5d", "- one\n- two", "--two words", "--custom=one\ntwo"} {
					accept(flag, value)
				}
				for _, name := range names {
					if name != "--help" && name != "-h" {
						check(want, flag, name)
					}
					check(want, flag, name+"=value")
					check(want, flag, name+"=one\ntwo")
					accept(flag + "=" + name)
				}
			}
		})
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(registry.Root())
	t.Logf("%d commands, %d options (%d taking values), %d cases", commands, options, values, cases)
}
