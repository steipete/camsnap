package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	osexec "os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/steipete/camsnap/internal/capture"
	mediaexec "github.com/steipete/camsnap/internal/exec"
)

func newWatchCmd() *cobra.Command {
	var flags captureFlagValues
	var action string
	var threshold float64
	var cooldown time.Duration
	var duration time.Duration
	var jsonOutput bool
	var tmpl string
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Run motion detection and execute an action",
		RunE: func(cmd *cobra.Command, args []string) error {
			if action == "" {
				return fmt.Errorf("--action is required (e.g., \"say motion\" or \"touch /tmp/motion\")")
			}
			if !(threshold > 0 && threshold < 1) {
				return fmt.Errorf("--threshold must be between 0 and 1 (e.g., 0.2)")
			}
			options, cameraName, err := flags.resolve(cmd, args, false)
			if err != nil {
				return err
			}
			if !mediaexec.HasBinary("ffmpeg") {
				return fmt.Errorf("ffmpeg not found in PATH")
			}
			ctx := cmd.Context()
			if duration > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, duration)
				defer cancel()
			}

			onLine := motionLineHandler(ctx, cameraName, cooldown, action, tmpl, jsonOutput, cmd)
			if options.Kind == capture.KindLocal {
				return runLocalCapture(ctx, localCaptureRequest{operation: localWatch, options: options, threshold: threshold, onLine: onLine, notice: cmd.PrintErrln})
			}
			ffArgs, err := capture.WatchArgs(options, threshold, runtime.GOOS)
			if err != nil {
				return err
			}
			return watchMotion(ctx, ffArgs, onLine)
		},
	}

	flags.bind(cmd, "Camera name to monitor", "Local snapshot backend (native|ffmpeg; watch always uses ffmpeg)")
	cmd.Flags().StringVar(&action, "action", "", "Command to execute when motion detected")
	cmd.Flags().Float64Var(&threshold, "threshold", 0.2, "Scene change threshold (0-1, higher = less sensitive)")
	cmd.Flags().DurationVar(&cooldown, "cooldown", 5*time.Second, "Cooldown between triggering actions")
	cmd.Flags().DurationVar(&duration, "duration", 0, "Optional max runtime (0 = until interrupted)")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Log motion events as JSON lines")
	cmd.Flags().StringVar(&tmpl, "action-template", "", "Optional template to build action command (placeholders: {camera},{score},{time})")
	return cmd
}

func watchMotion(ctx context.Context, ffArgs []string, onLine func(string)) error {
	logTail, exitErr, err := mediaexec.RunFFmpegWithStderrLines(ctx, ffArgs, onLine)
	if err != nil {
		return err
	}
	if exitErr != nil && ctx.Err() == nil {
		class := mediaexec.ClassifyError(logTail)
		return fmt.Errorf("ffmpeg exited: %w (%s)", exitErr, class)
	}
	return nil
}

func motionLineHandler(ctx context.Context, cameraName string, cooldown time.Duration, action string, tmpl string, jsonOutput bool, cmd *cobra.Command) func(string) {
	lastTrigger := time.Time{}
	return func(line string) {
		score, ok := parseSceneScore(line)
		if !ok {
			return
		}
		now := time.Now()
		if !lastTrigger.IsZero() && now.Sub(lastTrigger) < cooldown {
			return
		}
		lastTrigger = now
		act := action
		if tmpl != "" {
			act = applyTemplate(tmpl, cameraName, score, now)
		}
		if jsonOutput {
			cameraJSON, _ := json.Marshal(cameraName)
			cmd.Printf("{\"event\":\"motion\",\"camera\":%s,\"score\":%.3f,\"time\":\"%s\"}\n", cameraJSON, score, now.Format(time.RFC3339Nano))
		} else {
			cmd.Printf("event=motion camera=%s score=%.3f action=%q time=%s\n", cameraName, score, act, now.Format(time.RFC3339Nano))
		}
		if err := runAction(ctx, act, score, now, cameraName); err != nil && ctx.Err() == nil {
			cmd.PrintErrf("start motion action: %v\n", err)
		}
	}
}

func parseSceneScore(line string) (float64, bool) {
	_, part, ok := strings.Cut(line, "scene_score=")
	if !ok {
		return 0, false
	}
	for i, r := range part {
		if r != '.' && r != '-' && (r < '0' || r > '9') {
			part = part[:i]
			break
		}
	}
	val, err := strconv.ParseFloat(part, 64)
	if err != nil {
		return 0, false
	}
	return val, true
}

func runAction(ctx context.Context, action string, score float64, t time.Time, camera string) error {
	cmd := osexec.CommandContext(ctx, "sh", "-c", action)
	cmd.Env = append(os.Environ(),
		"CAMSNAP_SCORE="+fmt.Sprintf("%.3f", score),
		"CAMSNAP_TIME="+t.Format(time.RFC3339Nano),
		"CAMSNAP_CAMERA="+camera,
	)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func applyTemplate(tmpl, camera string, score float64, t time.Time) string {
	return strings.NewReplacer(
		"{camera}", camera,
		"{score}", fmt.Sprintf("%.3f", score),
		"{time}", t.Format(time.RFC3339Nano),
	).Replace(tmpl)
}
