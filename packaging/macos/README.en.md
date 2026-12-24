<div align="center">

<img src="../../assets/logo/png/logo-128.png" alt="" width="96">

# SmartThings PC Control for Mac

**Put your Mac to sleep, wake it, lock it and adjust it from SmartThings.**

Put the Mac to sleep from bed, bring up the lock screen with one tap of Wake, lock it while you're out.<br>
It waits quietly in the menu bar and needs no administrator rights.

[![macOS 14+](https://img.shields.io/badge/macOS-14%2B-000000?style=flat-square&logo=apple)](#install)
[![Preview](https://img.shields.io/badge/status-preview-f59e0b?style=flat-square)](#install)
[![MIT](https://img.shields.io/badge/license-MIT-3182f6?style=flat-square)](../../LICENSE)

[Install](#install) · [Troubleshooting](#troubleshooting) · [Development](#development) · [Windows and Linux](../../README.en.md) · [한국어](README.md)

</div>

<br>

## What it does

| Feature | What it does |
|---|---|
| ⚡ **Power** | Sleep, shutdown, restart. Cancel from the app or SmartThings during the grace period (5 min by default). Shutdown and restart must be allowed in the app first. |
| ⏰ **Wake and schedule** | One Wake command wakes a sleeping Mac and lights its display. Schedule one command up to 3 days ahead. |
| 🔒 **Screen** | Lock, screen off, screen on. Turning the screen on does not unlock the Mac. |
| 🔊 **Volume** | Volume and mute for the default output. External devices without system volume can't be adjusted. |
| ☀️ **Keep awake** | Hold off idle sleep. Sleep and shutdown you ask for still happen. |
| 🔋 **MacBook battery** | Level and charging state in SmartThings. |

> [!NOTE]
> There is no Telegram, WebUI, media playback, notifications, presets, running-app detection, usage card, hibernate or auto-update yet. SmartThings may still show some of those buttons; they do nothing on a Mac. The app's interface is in Korean only, so this guide gives the Korean labels.

<br>

## How it works

- The **menu bar app** waits while you are signed in. It keeps running with its window closed, and stops when you quit it or sign out.
- The same **Edge driver** as on Windows and Linux talks to the Mac from inside the hub, without going through the cloud.
- Reopening the app restores your last settings and control state. Quitting clears a pending schedule and keep-awake.

<br>

## Install

### 1. Build the app

You need Xcode or the Command Line Tools (Swift 5.10 or later) and Go 1.26.5 or later. Run this from the repository root.

```sh
./script/build_and_run.sh --build-only
mkdir -p ~/Applications
ditto "dist/SmartThings PC Control.app" "$HOME/Applications/SmartThings PC Control.app"
open "$HOME/Applications/SmartThings PC Control.app"
```

> [!WARNING]
> There is no Apple-notarized release yet, so you have to build from source. To update, choose **앱 종료** (Quit) in the menu bar, then replace the app the same way.

### 2. Connect to SmartThings

1. Open the [channel invite](https://bestow-regional.api.smartthings.com/invite/Kr2zNWYgpp2A), press **[Enroll]** and pick your hub, then **[Install]** the **SmartThings PC Control** driver.
2. In the Mac app, copy the generated **secret** (시크릿) and press **제어 켜기** (Turn on control). Allow local network access and incoming connections if macOS asks.
3. Open the SmartThings app → **[+] → Add device → Scan nearby**. The hub and the Mac must be on the **same subnet**.
4. Enter the same **secret** in the new device's settings and refresh. You're done when the Mac app shows **허브 연결됨** (Hub connected).

Turning the SmartThings switch off sends **shutdown** by default. To put the Mac to sleep instead, change the switch-off action in the device settings to sleep.

### 3. Turn on what you need

| Feature | How |
|---|---|
| Screen lock | Press **잠금 권한 요청** (Request lock permission) in the app and allow it in **System Settings → Privacy & Security**. It is under **Accessibility**; macOS 27.3 moved it to the section for overriding system and app protections. The app shows **입력 허용됨** (Input allowed) about 10 seconds later. |
| Wake | Turn on **Wake for network access** in System Settings. If you use both Ethernet and Wi-Fi, enter the Ethernet address as the **MAC address** in the SmartThings device settings. |
| Open at login | Keep the app on the internal drive and turn on **로그인 시 자동 실행**. |
| Shutdown and restart, sleep without the grace period | Press **제어 끄기** (Turn off control), turn on **종료 및 재시동 허용** (Allow shutdown and restart) or **잠자기만 즉시 실행** (Sleep immediately), then turn control back on. |

<br>

## Troubleshooting

| Symptom | Check |
|---|---|
| The Mac doesn't show up in the scan | Allow the app under **Privacy & Security → Local Network** and in the firewall, press **검색 수신 재시작** (Restart discovery) in the app and scan again. |
| Lock doesn't work | See whether the app shows **입력 허용됨**. After an update, remove the app from the permission list with **−** and add it again with **+**; toggling the switch may not be enough. |
| Sleep doesn't work | A grace period may be running. If the app shows a warning, check whether `SleepDisabled` is `1` in `pmset -g`: macOS is then blocking all sleep. |
| The Mac wakes but the display stays off | Try the screen-on command. The signal can be missed if another app uses UDP ports 9 and 7, or if Ethernet comes back late. |
| A Mac that is shut down doesn't turn on | Only a sleeping Mac can be woken. |
| Shutdown or restart doesn't work | Check **종료 및 재시동 허용** in the app and System Events under **Privacy & Security → Automation**. Unsaved documents can hold it up. |

The log is at `~/Library/Logs/SmartThingsPCControl/service.log`. The [test record](Tests/Hub.md) (Korean) lists the setup on which wake was checked.

<br>

## Security and privacy

- The secret is kept in the Keychain and never logged. Traffic to the hub is unencrypted HTTP, so use it only on a network you trust and don't forward its ports.
- Set **허용할 허브 IP** (Allowed hub IP) to accept commands from that address only. Wake packets carry no secret, so the display lights only for packets from the IP of a hub that has already authenticated.
- The screen lock permission lets an app type into other apps, and on macOS 27.3 also reach other apps and files. Grant it only to an app you built or trust.
- Data goes only to the SmartThings hub on your LAN, and no usage statistics are collected. Discovery replies include the host name, device ID, port, version, platform and whether a secret is set.
- Ports: TCP 5001 (commands), UDP 1900 (discovery), UDP 9 or 7 (wake).

To **uninstall**, turn off open at login, quit the app and move it to the Trash. To delete the secret, find `io.github.protomothis.smartthings-pc-control.macos` in Keychain Access.

<br>

## Development

The SwiftUI app (`packaging/macos`) runs the Go agent (`cmd/macos`) as a child process. Discovery, authentication and schedules use the same `service/*` packages as Windows and Linux. The tests use fake system commands, so they don't change the Mac's power state or Keychain.

```sh
go vet ./cmd/macos && go test -race ./cmd/macos ./service/stapi ./service/core
mkdir -p dist
swiftc -parse-as-library packaging/macos/Sources/Services/{Controller,SecretStore}.swift packaging/macos/Tests/ControlPreferences.swift -o dist/ControlPreferences && dist/ControlPreferences
```

- **Fixed signature**: a default build is signed differently every time, which drops the screen lock permission. Prefix the build with `STPC_SIGN_IDENTITY="certificate name"` to sign with a code signing certificate from your Keychain. A self-signed one works but does not replace Apple notarization.
- **Release**: pushing a `macos-v<version>` tag that matches `Info.plist` runs the checks and creates a prerelease **draft**.
