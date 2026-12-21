package cli

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/steipete/camsnap/internal/capture"
	mediaexec "github.com/steipete/camsnap/internal/exec"
)

func newClipCmd() *cobra.Command {
	var flags captureFlagValues
	var outPath string
	var duration, timeout time.Duration

	cmd := &cobra.Command{
		Use:   "clip",
		Short: "Record a short clip to a file",
		RunE: func(cmd *cobra.Command, args []string) error {
			if duration <= 0 {
				return fmt.Errorf("--dur must be > 0")
			}
			options, _, err := flags.resolve(cmd, args, false)
			if err != nil {
				return err
			}
			if !mediaexec.HasBinary("ffmpeg") {
				return fmt.Errorf("ffmpeg not found in PATH")
			}
			output, err := captureOutput(cmd, outPath, "clip", ".mp4")
			if err != nil {
				return err
			}

			ctx, cancel := mediaexec.WithTimeout(context.Background(), timeout)
			defer cancel()
			if options.Kind == capture.KindLocal {
				return runLocalCapture(ctx, localCaptureRequest{operation: localClip, options: options, output: output, duration: duration, notice: cmd.PrintErrln})
			}

			ffArgs, err := capture.ClipArgs(options, duration, output, runtime.GOOS)
			if err != nil {
				return err
			}
			return mediaexec.RunFFmpeg(ctx, ffArgs...)
		},
	}

	flags.bind(cmd, "Camera name to use", "Local snapshot backend (native|ffmpeg; clips always use ffmpeg)")
	cmd.Flags().StringVar(&outPath, "out", "", "Output file (e.g., clip.mp4)")
	cmd.Flags().DurationVar(&duration, "dur", 10*time.Second, "Clip duration (e.g., 10s)")
	cmd.Flags().DurationVar(&timeout, "timeout", 20*time.Second, "Timeout for ffmpeg invocation")
	cmd.Flags().BoolVar(&flags.noAudio, "no-audio", false, "Drop audio track")
	cmd.Flags().StringVar(&flags.audioCodec, "audio-codec", "", "Audio codec (default aac); ignored if --no-audio")
	return cmd
}
