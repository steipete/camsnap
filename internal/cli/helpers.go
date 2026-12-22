package cli

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/steipete/camsnap/internal/capture"
	"github.com/steipete/camsnap/internal/config"
)

func loadConfigFromFlag(cmd *cobra.Command) (config.Config, string, error) {
	path, err := cmd.Flags().GetString("config")
	if err != nil {
		return config.Config{}, "", fmt.Errorf("read config flag: %w", err)
	}
	if path == "" {
		path, err = config.DefaultConfigPath()
		if err != nil {
			return config.Config{}, "", err
		}
	}
	cfg, err := config.Load(path)
	return cfg, path, err
}

func withCaptureOutput(cmd *cobra.Command, path, kind, extension string, run func(string) error) error {
	if path != "" {
		return run(path)
	}
	tmp, err := os.CreateTemp("", "camsnap-*"+extension)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("close temp file: %w", err)
	}
	cmd.Printf("No --out provided, writing %s to %s\n", kind, tmp.Name())
	if err := run(tmp.Name()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

type captureFlagValues struct {
	cameraName   string
	transport    string
	stream       string
	client       string
	path         string
	rtspAuth     string
	noAudio      bool
	audioCodec   string
	device       string
	framerate    int
	videoSize    string
	warmup       time.Duration
	localBackend string
}

func (v *captureFlagValues) bind(cmd *cobra.Command, cameraHelp, backendHelp string) {
	flags := cmd.Flags()
	flags.StringVar(&v.cameraName, "camera", "", cameraHelp)
	flags.StringVar(&v.rtspAuth, "rtsp-auth", "auto", "RTSP auth mode: auto|basic|digest")
	flags.StringVar(&v.transport, "rtsp-transport", "tcp", "RTSP transport: tcp|udp")
	flags.StringVar(&v.stream, "stream", "", "RTSP path segment (stream1 or stream2); ignored if --path is set")
	flags.StringVar(&v.path, "path", "", "Custom RTSP path (overrides --stream), e.g., /Bfy... from UniFi Protect")
	flags.StringVar(&v.device, "device", "", "Local video device index, name, or /dev/videoN path")
	flags.IntVar(&v.framerate, "framerate", 30, "Local capture framerate")
	flags.StringVar(&v.videoSize, "video-size", "", "Local capture size (e.g., 1280x720)")
	flags.StringVar(&v.localBackend, "local-backend", "", backendHelp)
}

func (v captureFlagValues) resolve(cmd *cobra.Command, args []string, allowDefault bool) (capture.Options, string, error) {
	cam, err := selectCaptureCamera(cmd, args, v.cameraName, v.device, allowDefault)
	if err != nil {
		return capture.Options{}, "", err
	}
	options, err := resolveCaptureOptions(cam, v.overrides(cmd))
	if err != nil {
		return capture.Options{}, "", err
	}
	if options.Kind == capture.KindRTSP {
		if err := validateRTSPAuth(v.rtspAuth); err != nil {
			return capture.Options{}, "", err
		}
	}
	return options, cam.Name, nil
}

func validateRTSPClient(client string) error {
	switch client {
	case "", "ffmpeg", "gortsplib":
		return nil
	default:
		return fmt.Errorf("invalid --rtsp-client (use ffmpeg|gortsplib)")
	}
}

func validateRTSPAuth(mode string) error {
	switch strings.ToLower(mode) {
	case "", "auto", "basic", "digest":
		return nil
	default:
		return fmt.Errorf("invalid --rtsp-auth (use auto|basic|digest)")
	}
}

func (v captureFlagValues) overrides(cmd *cobra.Command) capture.Overrides {
	return capture.Overrides{
		Transport:    changed(cmd, "rtsp-transport", v.transport),
		Stream:       changed(cmd, "stream", v.stream),
		Client:       changed(cmd, "rtsp-client", v.client),
		Path:         changed(cmd, "path", v.path),
		RTSPAuth:     changed(cmd, "rtsp-auth", v.rtspAuth),
		NoAudio:      changed(cmd, "no-audio", v.noAudio),
		AudioCodec:   changed(cmd, "audio-codec", v.audioCodec),
		Device:       changed(cmd, "device", v.device),
		Framerate:    changed(cmd, "framerate", v.framerate),
		VideoSize:    changed(cmd, "video-size", v.videoSize),
		Warmup:       changed(cmd, "warmup", v.warmup),
		LocalBackend: changed(cmd, "local-backend", v.localBackend),
	}
}

func resolveCaptureOptions(cam config.Camera, overrides capture.Overrides) (capture.Options, error) {
	options, err := capture.Resolve(cam, overrides)
	if err != nil {
		return capture.Options{}, err
	}
	if options.Kind == capture.KindLocal && options.LocalBackend == "" {
		options.LocalBackend = defaultLocalBackend()
	}
	if options.Kind == capture.KindLocal && options.LocalBackend == capture.LocalBackendNative && !nativeLocalBackendAvailable() {
		return capture.Options{}, fmt.Errorf("native local capture backend is not available in this build; use --local-backend ffmpeg")
	}
	return options, nil
}

func changed[T any](cmd *cobra.Command, name string, value T) *T {
	if cmd.Flags().Changed(name) {
		return &value
	}
	return nil
}

var nativeDefaultCamera = findNativeDefaultCamera

func selectCaptureCamera(cmd *cobra.Command, args []string, cameraName, device string, useNativeDefault bool) (config.Camera, error) {
	if cameraName == "" && len(args) > 0 {
		cameraName = args[0]
	}
	if cameraName != "" && device != "" {
		return config.Camera{}, fmt.Errorf("camera name and --device are mutually exclusive")
	}
	if cameraName == "" && device == "" {
		if useNativeDefault {
			defaultDevice, ok, err := nativeDefaultCamera()
			if err != nil {
				return config.Camera{}, err
			}
			if ok {
				cmd.PrintErrln(fmt.Sprintf("No camera specified; using default camera %q", defaultDevice.Name))
				return config.Camera{Name: defaultDevice.Name, Protocol: "local", Device: defaultDevice.ID}, nil
			}
		}
		return config.Camera{}, fmt.Errorf("--camera or --device is required")
	}
	if device != "" {
		return config.Camera{Name: device, Protocol: "local", Device: device}, nil
	}

	cfg, _, err := loadConfigFromFlag(cmd)
	if err != nil {
		return config.Camera{}, err
	}
	cam, ok := config.FindCamera(cfg, cameraName)
	if !ok {
		return config.Camera{}, fmt.Errorf("camera %q not found", cameraName)
	}
	return cam, nil
}

func findNativeDefaultCamera() (localDevice, bool, error) {
	if runtime.GOOS == "linux" {
		return linuxDefaultCamera()
	}
	if !nativeLocalBackendAvailable() {
		return localDevice{}, false, nil
	}
	devices, err := nativeEnumerateLocalDevices()
	if err != nil {
		return localDevice{}, false, fmt.Errorf("enumerate native cameras: %w", err)
	}
	device, ok := defaultNativeDevice(devices)
	return device, ok, nil
}
