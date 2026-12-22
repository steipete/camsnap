package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/steipete/camsnap/internal/config"
)

func TestAddAndList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")

	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "add", "--name", "t1", "--host", "1.1.1.1", "--user", "u", "--pass", "p"})
	if err := root.Execute(); err != nil {
		t.Fatalf("add execute: %v", err)
	}

	var buf bytes.Buffer
	root = NewRootCommand("test")
	root.SetOut(&buf)
	root.SetArgs([]string{"--config", cfgPath, "list"})
	if err := root.Execute(); err != nil {
		t.Fatalf("list execute: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("t1")) {
		t.Fatalf("expected camera name in list output, got: %s", buf.String())
	}
}

func TestAddLocalCameraAndList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")

	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "add", "--name", "mbp", "--protocol", "local", "--device", "0", "--local-backend", "ffmpeg"})
	if err := root.Execute(); err != nil {
		t.Fatalf("add local execute: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Cameras) != 1 || cfg.Cameras[0].Protocol != "local" || cfg.Cameras[0].Device != "0" || cfg.Cameras[0].LocalBackend != "ffmpeg" || cfg.Cameras[0].Host != "" {
		t.Fatalf("local camera config = %#v", cfg.Cameras)
	}

	var output bytes.Buffer
	root = NewRootCommand("test")
	root.SetOut(&output)
	root.SetArgs([]string{"--config", cfgPath, "list"})
	if err := root.Execute(); err != nil {
		t.Fatalf("list local execute: %v", err)
	}
	if !strings.Contains(output.String(), "device=0 proto=local") {
		t.Fatalf("local list output = %q", output.String())
	}
}

func TestAddLocalCameraValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "device required", args: []string{"add", "--name", "mbp", "--protocol", "local"}, want: "--device is required"},
		{name: "host rejected", args: []string{"add", "--name", "mbp", "--protocol", "local", "--device", "0", "--host", "localhost"}, want: "--host is not valid"},
		{name: "RTSP flag rejected", args: []string{"add", "--name", "mbp", "--protocol", "local", "--device", "0", "--rtsp-transport", "udp"}, want: "--rtsp-transport is not valid"},
		{name: "local backend rejected for RTSP", args: []string{"add", "--name", "front", "--host", "192.0.2.1", "--local-backend", "native"}, want: "--local-backend is only valid"},
		{name: "invalid local backend", args: []string{"add", "--name", "mbp", "--protocol", "local", "--device", "0", "--local-backend", "quicktime"}, want: "invalid --local-backend"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			root := NewRootCommand("test")
			root.SetArgs(tt.args)
			err := root.Execute()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Execute error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestSnapAdHocLocalDevice(t *testing.T) {
	ffmpegPath, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", ffmpegPath)
	output := filepath.Join(t.TempDir(), "snap.jpg")

	root := NewRootCommand("test")
	root.SetArgs([]string{"snap", "--device", "0", "--local-backend", "ffmpeg", "--framerate", "24", "--video-size", "1280x720", "--warmup", "1500ms", "--out", output})
	if err := root.Execute(); err != nil {
		t.Fatalf("snap local: %v", err)
	}
	args := readRecordedArgs(t, argsPath)
	inputFormat := "avfoundation"
	inputDevice := "0"
	if runtime.GOOS == "linux" {
		inputFormat = "v4l2"
		inputDevice = "/dev/video0"
	}
	assertArgsContainSequence(t, args, "-f", inputFormat, "-framerate", "24", "-video_size", "1280x720", "-i", inputDevice)
	assertArgsContainSequence(t, args, "-t", "1.5", "-update", "1", "-q:v", "2", output)
}

func TestCaptureCameraAndDeviceAreMutuallyExclusive(t *testing.T) {
	t.Setenv("PATH", "")
	root := NewRootCommand("test")
	root.SetArgs([]string{"snap", "saved", "--device", "0", "--out", filepath.Join(t.TempDir(), "snap.jpg")})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("Execute error = %v", err)
	}
}

func TestLocalCaptureRejectsExplicitRTSPFlags(t *testing.T) {
	t.Setenv("PATH", "")
	root := NewRootCommand("test")
	root.SetArgs([]string{"snap", "--device", "0", "--rtsp-transport", "udp", "--out", filepath.Join(t.TempDir(), "snap.jpg")})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "RTSP and audio flags") {
		t.Fatalf("Execute error = %v", err)
	}
}

func TestSnapNoFFmpeg(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")
	cfg := config.Config{
		Cameras: []config.Camera{{
			Name:          "cam",
			Host:          "127.0.0.1",
			Port:          554,
			Protocol:      "rtsp",
			Username:      "u",
			Password:      "p",
			RTSPTransport: "udp",
			Stream:        "stream1",
		}},
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	t.Setenv("PATH", "")
	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "snap", "cam", "--out", filepath.Join(t.TempDir(), "snap.jpg")})
	if err := root.Execute(); err == nil {
		t.Fatalf("expected error due to missing ffmpeg")
	}
}

func TestCaptureTempOutput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	dir, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", dir)
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.Save(cfgPath, config.Config{Cameras: []config.Camera{{Name: "cam", Host: "127.0.0.1"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, kind, extension string }{
		{"snap", "snapshot", ".jpg"},
		{"clip", "clip", ".mp4"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var output bytes.Buffer
			root := NewRootCommand("test")
			root.SetOut(&output)
			root.SetArgs([]string{"--config", cfgPath, tc.command, "cam"})
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			args := readRecordedArgs(t, argsPath)
			path := args[len(args)-1]
			if filepath.Ext(path) != tc.extension || output.String() != "No --out provided, writing "+tc.kind+" to "+path+"\n" {
				t.Fatalf("reported %q for output %q", output.String(), path)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSnapCustomPathIsNotDuplicated(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")
	cfg := config.Config{
		Cameras: []config.Camera{{
			Name:     "cam",
			Host:     "127.0.0.1",
			Port:     554,
			Protocol: "rtsp",
			Path:     "/av_stream/ch0",
		}},
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	dir, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", dir)

	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "snap", "cam", "--out", filepath.Join(t.TempDir(), "snap.jpg")})
	if err := root.Execute(); err != nil {
		t.Fatalf("snap: %v", err)
	}

	assertArgsContainSequence(t, readRecordedArgs(t, argsPath), "-i", "rtsp://127.0.0.1:554/av_stream/ch0")
}

func TestSnapResolvesCameraDefaultsAndExplicitFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")
	cfg := config.Config{Cameras: []config.Camera{{
		Name: "cam", Host: "127.0.0.1", RTSPTransport: "udp", Stream: "stream2",
	}}}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	ffmpegPath, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", ffmpegPath)
	output := filepath.Join(t.TempDir(), "snap.jpg")

	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "snap", "cam", "--out", output})
	if err := root.Execute(); err != nil {
		t.Fatalf("snap with camera defaults: %v", err)
	}
	args := readRecordedArgs(t, argsPath)
	assertArgsContainSequence(t, args, "-rtsp_transport", "udp")
	assertArgsContainSequence(t, args, "-i", "rtsp://127.0.0.1:554/stream2")

	root = NewRootCommand("test")
	root.SetArgs([]string{
		"--config", cfgPath, "snap", "cam", "--out", output,
		"--rtsp-transport", "tcp", "--stream", "stream1",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("snap with explicit flags: %v", err)
	}
	args = readRecordedArgs(t, argsPath)
	assertArgsContainSequence(t, args, "-rtsp_transport", "tcp")
	assertArgsContainSequence(t, args, "-i", "rtsp://127.0.0.1:554/stream1")
}

func TestRootHelp(t *testing.T) {
	root := NewRootCommand("test")
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("--help: %v", err)
	}
	if !strings.Contains(output.String(), "camsnap [command]") {
		t.Fatalf("unexpected help: %s", output.String())
	}
}

func TestDoctorNoCameras(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := NewRootCommand("test")
	root.SetArgs([]string{"doctor"})
	if err := root.Execute(); err != nil {
		t.Fatalf("doctor: %v", err)
	}
}

func TestDiscoverNoDevices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := NewRootCommand("test")
	root.SetArgs([]string{"discover", "--timeout", "10ms"})
	if err := root.Execute(); err != nil && !errors.Is(err, syscall.ENETUNREACH) && !errors.Is(err, syscall.EHOSTUNREACH) {
		t.Fatalf("discover: %v", err)
	}
}

func TestWatchMissingAction(t *testing.T) {
	root := NewRootCommand("test")
	root.SetArgs([]string{"watch", "cam"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "--action is required") {
		t.Fatalf("missing action: %v", err)
	}
}

func TestClipResolvesAudioDefaultsAndExplicitFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfgPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "camsnap", "config.yaml")
	cfg := config.Config{Cameras: []config.Camera{{
		Name: "cam", Host: "127.0.0.1", NoAudio: true, AudioCodec: "pcm_alaw",
	}}}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	ffmpegPath, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", ffmpegPath)
	output := filepath.Join(t.TempDir(), "clip.mp4")

	root := NewRootCommand("test")
	root.SetArgs([]string{"--config", cfgPath, "clip", "cam", "--dur", "1s", "--out", output})
	if err := root.Execute(); err != nil {
		t.Fatalf("clip with camera defaults: %v", err)
	}
	args := readRecordedArgs(t, argsPath)
	assertArgsContainSequence(t, args, "-an")

	root = NewRootCommand("test")
	root.SetArgs([]string{
		"--config", cfgPath, "clip", "cam", "--dur", "1s", "--out", output,
		"--no-audio=false", "--audio-codec", "aac",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("clip with explicit flags: %v", err)
	}
	args = readRecordedArgs(t, argsPath)
	assertArgsContainSequence(t, args, "-c:a", "aac")
	for _, arg := range args {
		if arg == "-an" {
			t.Fatalf("explicit --no-audio=false did not override camera default: %v", args)
		}
	}
}

func makeRecordingStubFFmpeg(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "ffmpeg.args")
	script := filepath.Join(dir, "ffmpeg")
	content := []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >\"" + argsPath + "\"\nout=\"\"\nfor last in \"$@\"; do out=\"$last\"; done\n: >\"$out\"\nexit 0\n")
	if err := os.WriteFile(script, content, 0o755); err != nil {
		t.Fatalf("write stub ffmpeg: %v", err)
	}
	return dir, argsPath
}

func readRecordedArgs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ffmpeg args: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func assertArgsContainSequence(t *testing.T, args []string, sequence ...string) {
	t.Helper()
	for index := 0; index+len(sequence) <= len(args); index++ {
		matches := true
		for offset := range sequence {
			if args[index+offset] != sequence[offset] {
				matches = false
				break
			}
		}
		if matches {
			return
		}
	}
	t.Fatalf("ffmpeg args %v do not contain sequence %v", args, sequence)
}

func TestAddRejectsInvalidRTSPSettingsBeforeUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	saved := config.Camera{Name: "cam", Host: "camera.test", Port: 8554}
	if err := config.Save(path, config.Config{Cameras: []config.Camera{saved}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ flag, value string }{
		{"--rtsp-client", "typo"},
		{"--rtsp-transport", "http"},
		{"--port", "-1"},
		{"--port", "65536"},
		{"--host", "[::1]:65536"},
	} {
		t.Run(tc.flag+"="+tc.value, func(t *testing.T) {
			root := NewRootCommand("test")
			root.SetArgs([]string{"--config", path, "add", "--name", "cam", "--host", "localhost", tc.flag, tc.value})
			if err := root.Execute(); err == nil {
				t.Error("invalid RTSP settings accepted")
			}
			cfg, err := config.Load(path)
			if err != nil || len(cfg.Cameras) != 1 || cfg.Cameras[0] != saved {
				t.Fatalf("existing camera changed: %+v, %v", cfg, err)
			}
		})
	}
}

func TestSnapPreservesLegacyClientFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cam := config.Camera{Name: "cam", Host: "localhost", RTSPClient: "GORTSPLIB"}
	if err := config.Save(path, config.Config{Cameras: []config.Camera{cam}}); err != nil {
		t.Fatal(err)
	}
	dir, argsPath := makeRecordingStubFFmpeg(t)
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		client string
		warn   bool
	}{{"", true}, {"unknown", true}, {"ffmpeg", false}} {
		var stderr bytes.Buffer
		root := NewRootCommand("test")
		root.SetErr(&stderr)
		args := []string{"--config", path, "snap", "cam", "--out", filepath.Join(dir, "frame.jpg")}
		if tc.client != "" {
			args = append(args, "--rtsp-client", tc.client)
		}
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatalf("snap %q: %v", tc.client, err)
		}
		assertArgsContainSequence(t, readRecordedArgs(t, argsPath), "-i", "rtsp://localhost:554/stream1")
		if strings.Contains(stderr.String(), "using ffmpeg") != tc.warn {
			t.Errorf("snap %q: unexpected diagnostic %q", tc.client, stderr.String())
		}
	}
}

func TestFailedCaptureOnlyRemovesTemporaryOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.yaml")
	if err := config.Save(cfg, config.Config{Cameras: []config.Camera{{Name: "cam", Host: "localhost"}}}); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"snap", "clip"} {
		t.Run(command, func(t *testing.T) {
			out := filepath.Join(tmp, "existing")
			if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{nil, {"--out", out}} {
				root := NewRootCommand("test")
				root.SetArgs(append([]string{"--config", cfg, command, "cam"}, args...))
				if err := root.Execute(); err == nil {
					t.Fatal("expected capture failure")
				}
			}
			if files, err := os.ReadDir(tmp); err != nil || len(files) != 1 || files[0].Name() != "existing" {
				t.Fatalf("unexpected outputs after failure: %v, %v", files, err)
			}
		})
	}
}

func TestRTSPClipChecksVideoProgress(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	cfg := filepath.Join(dir, "config.yaml")
	if err := config.Save(cfg, config.Config{Cameras: []config.Camera{{Name: "cam", Host: "localhost"}}}); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
case " $* " in
  *" empty_output_stream "*) exit 2 ;;
  *" -progress pipe:1 "*) printf 'frame=0\nprogress=continue\nframe=%s\nprogress=end\n' "$FRAMES" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, frames := range []string{"0", "3"} {
		t.Setenv("FRAMES", frames)
		root := NewRootCommand("test")
		root.SetArgs([]string{"--config", cfg, "clip", "cam", "--out", filepath.Join(dir, "clip.mp4")})
		err := root.Execute()
		if frames == "0" && (err == nil || !strings.Contains(err.Error(), "no video frames")) {
			t.Errorf("expected empty video error, got %v", err)
		}
		if frames == "3" && err != nil {
			t.Errorf("valid video: %v", err)
		}
	}
}
