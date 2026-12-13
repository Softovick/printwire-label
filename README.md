# printwire-label

**English** · [Русский](README.ru.md)

[![CI](https://github.com/softovick/printwire-label/actions/workflows/ci.yml/badge.svg)](https://github.com/softovick/printwire-label/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Local label studio for **MXW01 / FunPrint** BLE thermal printers: a browser UI
and a terminal UI on top of one renderer and the
[`printwire-go`](https://github.com/softovick/printwire-go) driver.

The driver handles BLE discovery, connection, status, paper checks and raster
label printing. Nothing leaves the machine: the web server listens on
`127.0.0.1` only.

## Features

- Product label: name, specifications, serial number and QR payload.
- Live preview at the printer's native 203 dpi resolution.
- QR is generated on the server and printed unscaled, so modules stay square.
- Label sizes `50 × 30`, `40 × 30` and `30 × 20 mm`.
- All text shrinks together, not block by block, so the layout stays balanced.
- BLE printer discovery, optional address/MAC, copies.
- One binary plus a browser: Windows, Linux, macOS.
- TUI without a browser: `go run ./cmd/tui`.
- The TUI prints the same bitmap the web preview shows and saves it as PNG.

## Requirements

Go 1.25+ and a working Bluetooth adapter.

## Web UI

```bash
go run .
```

The app opens <http://127.0.0.1:8765/>. To skip the browser:

```bash
go run . -no-open
```

Flags:

```text
-listen 127.0.0.1:8765  local HTTP listen address
-no-open                do not open the browser
-version                print version and exit
```

Build:

```bash
go build -trimpath -o printwire-label .
```

## TUI

The terminal variant uses the same layout and driver:

```bash
go run ./cmd/tui
```

`Tab`/`Shift+Tab` — fields, `F2` — label size, `F3`/`F4` — copies, `F5` —
gap-label calibration, `Ctrl+P` — print, `Ctrl+S` — `labels/<serial>.png`,
`Ctrl+V` — open the PNG, `Ctrl+Q` — quit. The preview uses the terminal's
graphics protocol (Kitty, Sixel or iTerm2); without one it shows a hint instead
of a downscaled image. Force a protocol with
`-protocol kitty|sixel|iterm2|halfblocks`. Printing and PNG output are always at
native resolution.

Build:

```bash
go build -trimpath -o printwire-label-tui ./cmd/tui
```

### Linux

BlueZ and D-Bus are required (the Go driver talks to BlueZ over D-Bus):

```bash
sudo apt install bluez
sudo systemctl enable --now bluetooth
```

The user must be allowed to use BlueZ (usually through polkit or the
`bluetooth` group; otherwise run with `sudo`). Opening the browser needs
`xdg-open`; without a graphical session use `-no-open` and open
<http://127.0.0.1:8765/> manually.

Cross-build from another machine (the binary is static, `CGO_ENABLED=0`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o printwire-label .
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o printwire-label-arm64 .
```

WSL does not pass the Bluetooth adapter through, so BLE printing will not work
there.

## Printing

1. Close **FunPrint** on the phone: the printer accepts one BLE connection.
2. Power the printer on and press **Scan** in the app.
3. Check the layout and press **Print label**.

The printer has no gap sensor. Before the first print, align the edge of the
first label with the print head; after that the driver adds the inter-label gap
itself.

## Layout

For `label50x30` the server draws exactly `384 × 240` dots (48 × 30 mm):

```text
┌──────────────────────────────────────┐
│  ┌────────┐   Product name           │
│  │        │   ───────────────────    │
│  │  QR    │   specifications         │
│  │        │   ...                    │
│  └────────┘   S/N 000000              │
└──────────────────────────────────────┘
```

QR and text never overlap. If the content does not fit, the preview reports an
error and asks to shorten the text or QR payload.

## API

The web UI is a small HTTP server; it uses the same endpoints.

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/api/preview` | label JSON → preview PNG |
| `POST` | `/api/print` | label JSON → BLE print |
| `GET` | `/api/scan` | discover MXW01-compatible BLE devices |

Example:

```bash
curl -s http://127.0.0.1:8765/api/preview \
  -H 'Content-Type: application/json' \
  -d '{"name":"Widget","specs":"ABS · 180 g","serial":"SN-42","paper":"label50x30"}' \
  -o label.png
```

## Checks

```bash
go test ./...
go vet ./...
```

Tests cover all three label sizes, ink presence, text-overflow rejection, the
`/api/preview` PNG response and the TUI preview. Real printing needs a powered
printer and is not exercised by tests.

## Limitations

- Printing requires a visible BLE printer; close FunPrint on the phone.
- `30 × 20 mm` is the tightest format: a long QR URL may not fit, and the app
  returns a clear error.
- No authentication or external access: the server listens on loopback only.
- Positioning the first label is manual; MXW01 has no gap sensor.
