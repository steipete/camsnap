package cli

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/steipete/camsnap/internal/capture"
	mediaexec "github.com/steipete/camsnap/internal/exec"
	"github.com/steipete/camsnap/internal/rtspclient"
)

func newSnapCmd() *cobra.Command {
	var flags captureFlagValues
	var outPath string
	var timeout time.Duration

	cmd := &cobra.Command{
		Use:   "snap",
		Short: "Capture a single frame to a file",
		Long:  "Capture a single frame to a file. On Linux and in native macOS builds, omitting both the camera name and --device uses the default local camera.",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, _, err := flags.resolve(cmd, args, flags.localBackend != capture.LocalBackendFFmpeg)
			if err != nil {
				return err
			}
			if (options.Kind == capture.KindRTSP || options.LocalBackend == capture.LocalBackendFFmpeg) && !mediaexec.HasBinary("ffmpeg") {
				return fmt.Errorf("ffmpeg not found in PATH")
			}
			output, err := captureOutput(cmd, outPath, "snapshot", ".jpg")
			if err != nil {
				return err
			}

			ctx, cancel := mediaexec.WithTimeout(context.Background(), timeout)
			defer cancel()
			if options.Kind == capture.KindLocal {
				return runLocalCapture(ctx, localCaptureRequest{operation: localSnap, options: options, output: output, notice: cmd.PrintErrln})
			}

			if options.Client == "gortsplib" {
				return rtspclient.GrabFrameViaGort(ctx, options.URL, options.Transport, output, timeout)
			}

			ffArgs, err := capture.SnapArgs(options, output, runtime.GOOS)
			if err != nil {
				return err
			}
			return mediaexec.RunFFmpeg(ctx, ffArgs...)
		},
	}

	flags.bind(cmd, "Camera name to use", "Local snapshot backend (native|ffmpeg)")
	cmd.Flags().StringVar(&outPath, "out", "", "Output file (e.g., snap.jpg)")
	cmd.Flags().DurationVar(&timeout, "timeout", 10*time.Second, "Timeout for ffmpeg invocation")
	cmd.Flags().StringVar(&flags.client, "rtsp-client", "ffmpeg", "RTSP client: ffmpeg|gortsplib")
	cmd.Flags().DurationVar(&flags.warmup, "warmup", time.Second, "Local camera auto-exposure warmup")
	return cmd
}
