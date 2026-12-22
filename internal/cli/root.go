package cli

import (
	"fmt"

	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
)

// NewRootCommand wires the CLI tree.
func NewRootCommand(version string) *RootCommand {
	cmd := &cobra.Command{
		Use:           "camsnap",
		Short:         "camsnap captures frames and clips from RTSP cameras and local webcams",
		Long:          colorizeLong(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Example:       examples,
	}

	cmd.Version = version
	cmd.SetVersionTemplate("{{.Version}}\n")

	cmd.PersistentFlags().String("config", "", "Path to config file (default: $XDG_CONFIG_HOME/camsnap/config.yaml)")

	cmd.AddCommand(
		newAddCmd(),
		newListCmd(),
		newSnapCmd(),
		newClipCmd(),
		newDiscoverCmd(),
		newDevicesCmd(),
		newPTZCmd(),
		newSweepCmd(),
		newWatchCmd(),
		newDoctorCmd(),
		newVersionCmd(version),
	)

	return &RootCommand{Command: cmd}
}

const examples = `  camsnap add --name kitchen --host 192.168.0.175 --user tapo --pass secret --rtsp-transport udp --stream stream2
  camsnap snap kitchen --out shot.jpg
  camsnap snap --device 0 --out webcam.jpg
  camsnap devices
  camsnap ptz status --device 0
  camsnap clip kitchen --dur 5s --no-audio --out clip.mp4
  camsnap watch kitchen --threshold 0.2 --cooldown 5s --json --action 'touch /tmp/motion'
  camsnap doctor --probe --rtsp-transport udp
`

func colorizeLong() string {
	p := termenv.ColorProfile()
	g := termenv.String().Foreground(p.Color("#4caf50")).Styled
	b := termenv.String().Foreground(p.Color("#00acc1")).Styled
	r := termenv.String().Foreground(p.Color("#e53935")).Styled

	return fmt.Sprintf("%s %s\n\n%s\n  %s\n  %s\n  %s\n",
		b("camsnap"), "– capture frames/clips and motion from RTSP/ONVIF cameras and local webcams.",
		b("Common commands:"),
		g("snap")+"     grab a frame (positional camera name allowed)",
		g("clip")+"     short clip; drop audio with --no-audio",
		r("doctor")+"   checks ffmpeg, reachability, optional RTSP probe",
	)
}
