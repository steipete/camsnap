package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestValidateRTSPAuth(t *testing.T) {
	for _, mode := range []string{"", "auto", "basic", "DIGEST"} {
		if err := validateRTSPAuth(mode); err != nil {
			t.Errorf("%q: %v", mode, err)
		}
	}
	if validateRTSPAuth("unsupported") == nil {
		t.Fatal("accepted invalid auth mode")
	}
}

func TestSelectCaptureCameraUsesNativeDefault(t *testing.T) {
	previous := nativeDefaultCamera
	nativeDefaultCamera = func() (localDevice, bool, error) {
		return localDevice{ID: "default-id", Name: "Default Camera", IsDefault: true}, true, nil
	}
	defer func() { nativeDefaultCamera = previous }()

	cmd := &cobra.Command{}
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	cam, err := selectCaptureCamera(cmd, nil, "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if cam.Protocol != "local" || cam.Device != "default-id" || cam.Name != "Default Camera" {
		t.Fatalf("selected camera = %#v", cam)
	}
	if got := stderr.String(); !strings.Contains(got, `No camera specified; using default camera "Default Camera"`) {
		t.Fatalf("stderr = %q", got)
	}
}

func TestSelectCaptureCameraKeepsDeviceRequiredWithoutDefault(t *testing.T) {
	previous := nativeDefaultCamera
	nativeDefaultCamera = func() (localDevice, bool, error) { return localDevice{}, false, nil }
	defer func() { nativeDefaultCamera = previous }()

	cmd := &cobra.Command{}
	for _, useNativeDefault := range []bool{false, true} {
		if _, err := selectCaptureCamera(cmd, nil, "", "", useNativeDefault); err == nil || err.Error() != "--camera or --device is required" {
			t.Fatalf("useNativeDefault=%t error = %v", useNativeDefault, err)
		}
	}
}

func TestSelectCaptureCameraPropagatesEnumerationError(t *testing.T) {
	previous := nativeDefaultCamera
	nativeDefaultCamera = func() (localDevice, bool, error) {
		return localDevice{}, false, fmt.Errorf("enumerate native cameras: bridge failure")
	}
	defer func() { nativeDefaultCamera = previous }()

	cmd := &cobra.Command{}
	_, err := selectCaptureCamera(cmd, nil, "", "", true)
	if err == nil || !strings.Contains(err.Error(), "enumerate native cameras") {
		t.Fatalf("error = %v", err)
	}
}
