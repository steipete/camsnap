// Package mediaexec wraps external command execution helpers.
package mediaexec

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const ffmpegLogTailLines = 20

var rtspURLPattern = regexp.MustCompile(`(?i)rtsps?://[^\s]+`)

// RunFFmpeg executes ffmpeg with a timeout, returning combined output on error.
func RunFFmpeg(ctx context.Context, args ...string) error {
	_, err := RunFFmpegWithOutput(ctx, args...)
	return err
}

// RunFFmpegClip also checks for audio-only output when the first keyframe arrives too late.
func RunFFmpegClip(ctx context.Context, args ...string) error {
	var progress strings.Builder
	_, err := runFFmpeg(ctx, &progress, append([]string{"-progress", "pipe:1"}, args...)...)
	if err != nil {
		return err
	}
	// FFmpeg 4.2 supports empty_output but cannot check each stream separately.
	var frames string
	for line := range strings.SplitSeq(progress.String(), "\n") {
		if count, ok := strings.CutPrefix(line, "frame="); ok {
			frames = strings.TrimSpace(count)
		}
	}
	if progress.Len() > 0 && (frames == "" || frames == "0") {
		return fmt.Errorf("ffmpeg produced no video frames; try a longer --dur to include a keyframe")
	}
	return nil
}

// RunFFmpegWithOutput returns combined stdout/stderr output alongside error.
func RunFFmpegWithOutput(ctx context.Context, args ...string) (string, error) {
	return runFFmpeg(ctx, nil, args...)
}

func runFFmpeg(ctx context.Context, stdout io.Writer, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var output strings.Builder
	if stdout == nil {
		stdout = &output
	}
	cmd.Stdout, cmd.Stderr = stdout, &output
	err := cmd.Run()
	safeOutput := redactRTSPCredentials(output.String())
	if err != nil {
		safeArgs := make([]string, len(args))
		for i, arg := range args {
			safeArgs[i] = redactRTSPCredentials(arg)
		}
		return safeOutput, fmt.Errorf("ffmpeg %v failed: %w\n%s", safeArgs, err, safeOutput)
	}
	return safeOutput, nil
}

// RunFFmpegWithStderrLines streams ffmpeg stderr to a callback. It returns a
// short log tail, an ffmpeg exit error, and any process setup or log read error.
func RunFFmpegWithStderrLines(ctx context.Context, args []string, onLine func(string)) (string, error, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", nil, fmt.Errorf("stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return "", nil, fmt.Errorf("start ffmpeg: %w", err)
	}

	logTail := make([]string, 0, ffmpegLogTailLines)
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		line := scanner.Text()
		logTail = append(logTail, line)
		if len(logTail) > ffmpegLogTailLines {
			logTail = logTail[1:]
		}
		if onLine != nil {
			onLine(line)
		}
	}
	if err := scanner.Err(); err != nil {
		// No reader remains to drain stderr; stop the writer before waiting.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return strings.Join(logTail, "\n"), nil, fmt.Errorf("read ffmpeg logs: %w", err)
	}
	return strings.Join(logTail, "\n"), cmd.Wait(), nil
}

func redactRTSPCredentials(text string) string {
	return rtspURLPattern.ReplaceAllStringFunc(text, func(rawURL string) string {
		schemeEnd := strings.Index(rawURL, "://")
		if schemeEnd < 0 {
			return rawURL
		}
		authorityStart := schemeEnd + len("://")
		tail := rawURL[authorityStart:]
		authorityEnd := len(tail)
		if i := strings.IndexAny(tail, "/?#"); i >= 0 {
			authorityEnd = i
		}
		at := strings.LastIndex(tail[:authorityEnd], "@")
		if at < 0 {
			return rawURL
		}
		return rawURL[:authorityStart] + "REDACTED@" + tail[at+1:]
	})
}

// WithTimeout returns a derived context that times out.
func WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, d)
}

// HasBinary reports whether a named executable is available in PATH.
func HasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ClassifyError inspects ffmpeg stderr to differentiate common failures.
func ClassifyError(stderr string) string {
	lower := strings.ToLower(stderr)
	switch {
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "failed to create avcapturedeviceinput") ||
		strings.Contains(lower, "not authorized to capture video"):
		return "permission"
	case strings.Contains(lower, "401") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "auth"):
		return "auth"
	case strings.Contains(lower, "connection refused"):
		return "network-refused"
	case strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout"):
		return "network-timeout"
	case strings.Contains(lower, "not found") || strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "could not find video device"):
		return "not-found"
	default:
		return "unknown"
	}
}
