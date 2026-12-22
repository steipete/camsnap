# RTSP camera setup

camsnap stores connection defaults per camera so capture commands can stay short. Command flags override saved values when you need a one-off change.

## Connection controls

The main compatibility controls are:

| Setting | Values | Purpose |
| --- | --- | --- |
| `--rtsp-transport` | `tcp`, `udp` | Select the RTSP transport. |
| `--stream` | `stream1`, `stream2` | Select a conventional stream path. |
| `--rtsp-client` | `ffmpeg`, `gortsplib` | Select the snapshot client. |
| `--rtsp-auth` | `auto`, `basic`, `digest` | Accept a legacy mode value. The client negotiates authentication automatically. |
| `--path` | camera-specific path | Replace the conventional stream path. |
| `--no-audio` | flag | Remove audio from clips. |
| `--audio-codec` | for example, `aac` | Transcode clip audio. |

`add` checks the RTSP client, transport, and port before replacing a saved camera. For compatibility with existing scripts and saved cameras, `snap` warns and continues with ffmpeg for unrecognized client names. Only the exact value `gortsplib` selects the H.264 client.

Saved `protocol` values such as `RTSP` and `RtSpS` are case-insensitive. Credentials, paths, and query strings retain their original case.

Save recurring controls with the camera:

```sh
camsnap add --name kitchen --host 192.168.1.50 \
  --user camera --pass 'camera-password' \
  --rtsp-transport udp --stream stream2 --rtsp-client gortsplib
```

Use `--rtsp-transport`, `--stream`, or `--path` with `snap`, `clip`, and `watch`. Of these three commands, only `snap` accepts `--rtsp-client`. Audio controls apply to `clip`. The `--rtsp-auth` flag is accepted on capture commands and `doctor` and cannot be saved with `add`.

## Tokenized stream paths

Custom paths retain query strings and percent escapes. Quote paths containing shell characters, for example `--path '/cam/realmonitor?channel=1&subtype=0'`.

Some cameras use an opaque RTSP path instead of `stream1` or `stream2`. Save the path from a tokenized RTSP URL, such as a UniFi Protect stream, with `--path`:

```sh
camsnap add --name living-room --host 192.168.1.1 --port 7447 \
  --protocol rtsp --path Bfy47SNWz9n2WRrw
camsnap snap living-room --out living-room.jpg
```

To use a conventional stream for one `snap`, `clip`, or `watch` invocation, pass `--path "" --stream stream2`. This ignores the stored path without editing the camera. On `add`, the same flags replace the saved path with the stream selection. `--path=` also works. Whitespace and a missing value are errors.

```sh
camsnap snap living-room --path Bfy47SNWz9n2WRrw --out living-room.jpg
camsnap clip living-room --path Bfy47SNWz9n2WRrw --dur 5s \
  --out living-room.mp4
```

The `snap --timeout` deadline covers RTSP and RTSPS connection setup, the wait for a frame, and image encoding. Increase it when a stream needs longer to deliver its first keyframe. Set `--timeout 0` to disable the overall deadline. The RTSP client can still time out on network inactivity.

With `--rtsp-client gortsplib`, snapshots use the first H.264 keyframe and the camera's session or in-stream codec parameters. Other video codecs require the ffmpeg client.

## Diagnose a camera

`doctor` checks whether ffmpeg is available, tests each saved camera's network endpoint, and can run a short ffmpeg probe:

```sh
camsnap doctor --probe --rtsp-transport udp
```

Capture failures redact RTSP credentials before printing ffmpeg diagnostics.

## IPv6 hosts and discovery

`discover` declares the ONVIF network namespace for cameras that check the device type in discovery probes. Its suggestions omit the ONVIF service port because it is independent of the RTSP port. `add` defaults to RTSP port 554; pass `--port` when the camera uses a different one.

Use a bare IPv6 address with a separate port, such as `--host '2001:db8::1' --port 8554`. Link-local addresses need the local interface scope, for example `--host 'fe80::1%en0'`. Store the raw scope delimiter `%` in `--host`; camsnap escapes it when building the RTSP URL.

Previously saved bracketed authorities with URI-escaped scopes, such as `[fe80::1%25en0]:8554`, retain their meaning. Prefer bare addresses with a separate `--port` for new entries, including numeric scope IDs.
