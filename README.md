<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme-banner-dark.png">
  <img src="docs/assets/readme-banner-light.png" alt="camsnap: your cameras, in your terminal. A kitchen camera spots a cat reaching for a fish, and camsnap watch reports the motion and runs a command.">
</picture>

[![CI](https://img.shields.io/github/actions/workflow/status/steipete/camsnap/ci.yml?branch=main&style=flat-square&label=ci)](https://github.com/steipete/camsnap/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/steipete/camsnap?style=flat-square)](https://github.com/steipete/camsnap/releases/latest)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-555?style=flat-square)](#platform-support)
[![License](https://img.shields.io/github/license/steipete/camsnap?style=flat-square)](LICENSE)
[![Homebrew](https://img.shields.io/badge/Homebrew-steipete%2Ftap-FBB040?style=flat-square&logo=homebrew)](https://github.com/steipete/homebrew-tap)

**camsnap** takes snapshots and short clips from your network cameras, and runs a command of your choice when something moves. It finds ONVIF cameras on your network and captures over RTSP. On macOS and Linux it can use local webcams too.

[Install](#install) · [Quick start](#quick-start) · [Commands](#commands) · [Motion actions](#motion-actions) · [Camera sources](#camera-sources) · [Changelog](CHANGELOG.md)

## Install

The Homebrew formula installs `ffmpeg` on macOS and Linux.

```sh
brew install steipete/tap/camsnap
```

Prebuilt binaries for macOS, Linux, and Windows are available from [GitHub Releases](https://github.com/steipete/camsnap/releases/latest). Install `ffmpeg` separately when using a release binary; Windows supports RTSP cameras but not local webcams.

You can also run camsnap in a container or build it from source. See [Docker usage](docs/docker.md) or [Development](#development).

## Quick start

Add an RTSP camera, confirm the saved configuration, then capture a frame:

```sh
camsnap add --name kitchen --host 192.168.1.50 \
  --user camera --pass 'camera-password'
camsnap list
camsnap snap kitchen --out kitchen.jpg
```

Replace the example host and credentials with values from your camera.

The default RTSP transport is TCP and the default stream is `stream1`. Use camera-specific defaults when needed:

```sh
camsnap add --name kitchen --host 192.168.1.50 \
  --user camera --pass 'camera-password' \
  --rtsp-transport udp --stream stream2 --rtsp-client gortsplib
```

camsnap stores configuration in `~/.config/camsnap/config.yaml`, or `$XDG_CONFIG_HOME/camsnap/config.yaml` when `XDG_CONFIG_HOME` is set. The file contains camera credentials in plain text and is written with user-only permissions. Use `--config` to choose another path.

## Commands

| Command | Purpose |
| --- | --- |
| `add` | Add or update a saved RTSP or local camera. |
| `list` | List saved cameras without exposing passwords. |
| `snap` | Capture one frame to a file. |
| `clip` | Record a short clip. |
| `watch` | Detect scene changes and run a shell action. |
| `discover` | Find ONVIF devices on the local network. |
| `devices` | List local video inputs. |
| `ptz` | Control pan, tilt, and zoom on supported USB webcams. |
| `sweep` | Capture verified frames across a local PTZ camera's pan arc. |
| `doctor` | Check `ffmpeg`, connectivity, and optional capture probes. |

Run `camsnap <command> --help` or `camsnap help <command>` for the complete flags and defaults. A standalone `--help` or `-h` anywhere before `--` shows help for the selected command, even where a value is missing. No camera command runs.

Omit an option to use its default. Blank values and blank camera names are errors, with one exception for [clearing an RTSP path](docs/rtsp-cameras.md#tokenized-stream-paths).

Option values can start with a dash, as in `--user -name`, `--name "- porch"`, or `--pan -10`. If the value is itself a flag or looks like a long option, use `=` to pass it literally, as in `--user=--help`. Put a positional camera name starting with a dash after `--`, as in `camsnap snap -- "- porch"`.

### Clips

For RTSP clips, camsnap copies the video stream and encodes audio as AAC by default. Use `--no-audio` for silent clips or `--audio-codec` to override a saved codec.

```sh
camsnap clip kitchen --dur 5s --no-audio --out kitchen.mp4
camsnap clip kitchen --dur 5s --audio-codec aac --out kitchen.mp4
```

When `--out` is omitted, `snap` and `clip` print the temporary file path and remove the file if capture fails.
Clip durations accept fractional seconds, for example `--dur 250ms` or `--dur 1.5s`. A copied RTSP video needs a keyframe within that interval. If ffmpeg reports empty output or no video frames, try a longer clip.

### Motion actions

`watch` uses ffmpeg scene-change detection and applies a cooldown between actions. Set `--threshold` to a finite number greater than 0 and less than 1. The filter uses the full threshold precision, even when the event log rounds scores to three decimal places.

```sh
camsnap watch kitchen --threshold 0.2 --cooldown 5s --json \
  --action 'touch /tmp/camsnap-motion'
```

Actions run asynchronously with the current environment (including `PATH`) plus `CAMSNAP_CAMERA`, `CAMSNAP_SCORE`, and `CAMSNAP_TIME`. Completed action processes are reaped while monitoring continues. `--json` writes one JSON object per line, with camera names escaped for JSON. Pass `--duration` to stop after a fixed interval or `--action-template` to interpolate `{camera}`, `{score}`, and `{time}` into the command once per event.

### Discovery and diagnostics

Find ONVIF cameras on the current network, then check saved cameras:

```sh
camsnap discover --info
camsnap doctor --probe
```

`discover --info` attempts ONVIF device-information requests after discovery finishes and uses saved credentials for matching hosts. `--timeout` applies separately to discovery and to each device-information request. Failed requests retain the discovered camera listing and show a recovery hint. `doctor --probe` classifies authentication, network, local-device, and macOS Camera permission failures.

## Camera sources

### RTSP and RTSPS

Saved cameras can set defaults for transport, stream, RTSP client, audio handling, and an explicit stream path. Command flags override those defaults.

Use `--path` for cameras whose stream URL contains an opaque token instead of `stream1` or `stream2`. See [RTSP camera setup](docs/rtsp-cameras.md) for tokenized UniFi Protect streams and tuning controls.

### Local webcams

On macOS, official builds use native AVFoundation for device listing and snapshots; clips and motion detection use ffmpeg. Linux uses v4l2 through ffmpeg.

```sh
camsnap devices
camsnap snap --device 0 --out webcam.jpg
camsnap ptz status --device 0
camsnap ptz goto --device 0 --pan 12.5 --tilt -5 --zoom 50
camsnap ptz move --device 0 --pan -10 --zoom 5
camsnap ptz home --device 0
camsnap ptz goto --device 0 --pan 45 --settle 3s --timeout 6s
camsnap sweep --device 0 --from -45 --to 45 --steps 7 --out-dir panorama
```

On macOS, PTZ commands keep the selected camera streaming while reading or changing its position, so they require macOS Camera permission. Motion commands verify the observed position after `--settle` (default `2s`) and fail if it does not stabilize before `--timeout` (default `5s`).

`sweep` is macOS-only and keeps one native capture session open across the entire arc and writes numbered JPEG frames plus `manifest.json`. The manifest records requested and observed pan/tilt for each frame; failed positions are retained and reported with a non-zero exit status. Add `--fail-fast` to stop after the first failed position, or `--json` to print the manifest.

See [Local webcams](docs/local-webcams.md) for macOS permissions, stable device selectors, and backend selection. The [Linux and Omarchy examples](docs/local-webcams.md#linux-and-omarchy) cover V4L2 device paths and hardware controls.

## Platform support

| Platform | RTSP cameras | Local webcams |
| --- | --- | --- |
| macOS 14+ | Yes | Native snapshots; ffmpeg clips and motion |
| Linux | Yes | v4l2 through ffmpeg |
| Windows | Yes | No |
| Docker | Yes | No direct device capture |

## Development

Source builds require Go 1.27 or newer and `ffmpeg` on `PATH`; Go 1.27.5 is the preferred build toolchain.

macOS CI uses the Apple Silicon `xcode-27` runner, keeps a macOS 14 deployment target for both architectures, and smoke-tests Intel binaries under Rosetta. Release CI builds snapshot archives on pull requests and main pushes. Dispatch `release.yml` on main with `dry_run: true` and the current release tag to build without publishing archives, updating the Homebrew tap, or pushing container images.

```sh
make build
make all
```

`make all` formats, lints and tests the tree. Install `goimports` and `golangci-lint` before running it. For the release and tap checks, see the [release checklist](docs/RELEASING.md).

`make build` embeds the Camera usage description and signs the binary on macOS. Run `go run ./cmd/camsnap --help` for an unsigned source invocation that does not access a local camera.

## License

[MIT](LICENSE)
