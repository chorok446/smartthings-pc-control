<div align="center">

<img src="../../assets/logo/png/logo-128.png" alt="" width="96">

# SmartThings PC Control for Mac

**SmartThings로 Mac을 재우고, 깨우고, 잠그고, 조절하세요.**

침대에서 Mac 재우기, 깨우기 한 번으로 잠금 화면 띄우기, 외출 중에 화면 잠그기까지.<br>
메뉴 막대에서 조용히 대기하고, 관리자 권한은 필요 없어요.

[![macOS 14+](https://img.shields.io/badge/macOS-14%2B-000000?style=flat-square&logo=apple)](#설치)
[![미리보기](https://img.shields.io/badge/상태-미리보기-f59e0b?style=flat-square)](#설치)
[![MIT](https://img.shields.io/badge/라이선스-MIT-3182f6?style=flat-square)](../../LICENSE)

[설치 방법](#설치) · [문제 해결](#문제-해결) · [개발](#개발) · [Windows · Linux](../../README.md) · [English](README.en.md)

</div>

<br>

## 이런 걸 할 수 있어요

| 기능 | 설명 |
|---|---|
| ⚡ **전원** | 잠자기 · 종료 · 재시동. 유예(기본 5분) 동안 앱이나 SmartThings에서 취소할 수 있어요. 종료 · 재시동은 앱에서 허용해야 동작해요. |
| ⏰ **깨우기와 예약** | 깨우기 한 번으로 잠자는 Mac을 깨우고 화면까지 켜요. 3일 뒤까지 한 건을 예약할 수 있어요. |
| 🔒 **화면** | 화면 잠금 · 끄기 · 켜기. 화면을 켜도 잠금은 풀리지 않아요. |
| 🔊 **볼륨** | 기본 출력 기기의 볼륨 · 음소거. 시스템 볼륨을 지원하지 않는 외장 장치는 조절할 수 없어요. |
| ☀️ **잠들지 않기** | 자동 잠자기를 막아요. 직접 보낸 잠자기 · 종료는 그대로 실행돼요. |
| 🔋 **MacBook 배터리** | 잔량과 충전 상태를 SmartThings에서 봐요. |

> [!NOTE]
> 텔레그램 · WebUI · 미디어 재생 · PC 알림 · 프리셋 · 앱 감지 · 사용률 · 최대 절전 · 자동 업데이트는 아직 없어요. SmartThings에 버튼이 보여도 Mac에서는 실행되지 않아요.

<br>

## 어떻게 동작하나요

- **메뉴 막대 앱**은 로그인한 동안 대기해요. 창을 닫아도 계속 동작하고, 앱을 종료하거나 로그아웃하면 멈춰요.
- Windows · Linux와 같은 **Edge 드라이버**가 클라우드를 거치지 않고 허브 안에서 Mac과 바로 이야기해요.
- 화면은 macOS 언어를 따라 한국어나 영어로 보여요. 그 밖의 언어에서는 영어로 나와요.
- 앱을 다시 열면 마지막 설정과 제어 상태를 복원해요. 남은 예약과 잠들지 않기는 앱을 종료하면 해제돼요.

<br>

## 설치

### 1. 앱 빌드하기

Xcode 또는 Command Line Tools(Swift 5.10 이상)와 Go 1.26.5 이상이 필요해요. 저장소 루트에서 실행하세요.

```sh
./script/build_and_run.sh --build-only
mkdir -p ~/Applications
ditto "dist/SmartThings PC Control.app" "$HOME/Applications/SmartThings PC Control.app"
open "$HOME/Applications/SmartThings PC Control.app"
```

> [!WARNING]
> 아직 Apple 공증을 받은 배포판이 없어서 소스에서 빌드해야 해요. 업데이트할 때는 메뉴 막대에서 **앱 종료**를 누른 뒤 같은 방법으로 교체하세요.

### 2. SmartThings에 연결하기

1. [채널 초대 링크](https://bestow-regional.api.smartthings.com/invite/Kr2zNWYgpp2A)를 열고 **[Enroll]** → 허브를 고른 뒤, **SmartThings PC Control** 드라이버를 **[Install]** 하세요.
2. Mac 앱에서 자동으로 만든 **시크릿**을 복사하고 **제어 켜기**를 누르세요. macOS가 물으면 로컬 네트워크와 수신 연결을 허용하세요.
3. SmartThings 앱 **[+] → 기기 추가 → 주변 기기 검색**을 누르세요. 허브와 Mac은 **같은 서브넷**에 있어야 해요.
4. 새 장치의 설정에 같은 **시크릿**을 넣고 새로고침하세요. Mac 앱에 **허브 연결됨**이 보이면 끝이에요.

SmartThings 스위치를 끄면 기본으로 **종료**를 보내요. Mac을 재우려면 장치 설정의 **스위치 끄기 동작**을 **절전**으로 바꾸세요.

### 3. 필요한 기능 켜기

| 기능 | 하는 법 |
|---|---|
| 화면 잠금 | 앱에서 **잠금 권한 요청**을 누르고 **시스템 설정 → 개인정보 보호 및 보안**에서 허용하세요. macOS 27.3에서는 **시스템 및 앱 보호 기능 오버라이드**, 이전 버전에서는 **손쉬운 사용**에 있어요. 10초쯤 뒤 **입력 허용됨**으로 바뀌어요. |
| 깨우기 | 시스템 설정에서 **네트워크 접근 시 깨우기**를 켜세요. 유선과 Wi-Fi를 함께 쓰면 SmartThings 장치 설정의 **MAC 주소**에 유선 주소를 넣으세요. |
| 로그인 시 자동 실행 | 앱을 내장 드라이브에 둔 뒤 앱에서 켜세요. |
| 종료 · 재시동, 유예 없는 잠자기 | **제어 끄기**를 누른 뒤 **종료 및 재시동 허용**이나 **잠자기만 즉시 실행**을 켜고 다시 제어를 켜세요. |

<br>

## 문제 해결

| 증상 | 확인 |
|---|---|
| 주변 기기 검색에 안 나와요 | **개인정보 보호 및 보안 → 로컬 네트워크**와 방화벽에서 앱을 허용했는지 보고, 앱의 **검색 수신 재시작**을 누른 뒤 다시 검색하세요. |
| 잠금이 안 돼요 | 앱에 **입력 허용됨**이 보이는지 확인하세요. 업데이트한 뒤라면 권한 목록에서 앱을 **−**로 지우고 **+**로 다시 추가하세요. 스위치만 껐다 켜면 안 될 수 있어요. |
| 잠자기가 안 돼요 | 유예 중인지 보세요. 앱에 차단 경고가 있으면 `pmset -g`의 `SleepDisabled`가 `1`인지 확인하세요. macOS가 모든 잠자기를 막은 상태예요. |
| 깨어나도 화면이 꺼져 있어요 | **명령 목록 → 화면 켜기**를 눌러 보세요. UDP 9 · 7번 포트를 다른 앱이 쓰거나 유선 연결이 늦게 돌아오면 신호를 놓칠 수 있어요. |
| 완전히 끈 Mac이 안 켜져요 | 잠자는 Mac만 깨울 수 있어요. |
| 종료 · 재시동이 안 돼요 | **종료 및 재시동 허용**과 **개인정보 보호 및 보안 → 자동화**의 System Events를 확인하세요. 저장하지 않은 문서가 있으면 멈출 수 있어요. |

로그는 `~/Library/Logs/SmartThingsPCControl/service.log`에 있어요. 깨우기를 확인한 환경은 [검증 기록](Tests/Hub.md)을 보세요.

<br>

## 보안과 개인정보

- 시크릿은 키체인에 저장하고 로그에 남기지 않아요. 허브와는 암호화되지 않은 HTTP로 통신하니 신뢰하는 네트워크에서만 쓰고 포트 포워딩은 하지 마세요.
- **허용할 허브 IP**를 정하면 그 주소의 명령만 받아요. 깨우기 신호에는 시크릿이 없어서, 이미 인증한 허브의 IP에서 온 신호에만 화면을 켜요.
- 화면 잠금 권한은 다른 앱에도 키를 입력할 수 있고, macOS 27.3에서는 다른 앱과 파일에도 접근할 수 있어요. 직접 빌드했거나 신뢰하는 앱에만 허용하세요.
- 정보는 같은 LAN의 SmartThings 허브로만 보내고, 사용 통계는 모으지 않아요. 기기 검색에는 호스트 이름 · 기기 ID · 포트 · 버전 · 플랫폼 · 시크릿 설정 여부로 응답해요.
- 포트는 TCP 5001(명령), UDP 1900(검색), UDP 9 또는 7(깨우기)을 써요.

**제거**하려면 로그인 시 자동 실행을 끄고 앱을 종료한 뒤 휴지통으로 옮기세요. 시크릿은 키체인 접근에서 `io.github.protomothis.smartthings-pc-control.macos`를 찾아 지우세요.

<br>

## 개발

SwiftUI 앱(`packaging/macos`)이 Go 에이전트(`cmd/macos`)를 자식 프로세스로 실행해요. 검색 · 인증 · 예약은 Windows · Linux와 같은 `service/*`를 써요. 테스트는 가짜 시스템 명령을 쓰므로 Mac의 전원 상태나 키체인을 바꾸지 않아요.

```sh
go vet ./cmd/macos && go test -race ./cmd/macos ./service/stapi ./service/core
mkdir -p dist
swiftc -parse-as-library packaging/macos/Sources/Services/{Controller,SecretStore}.swift packaging/macos/Tests/ControlPreferences.swift -o dist/ControlPreferences && dist/ControlPreferences
./script/check_macos_strings.sh   # 빠진 영어 번역 찾기
```

- **고정 서명**: 기본 빌드는 새로 만들 때마다 서명이 달라져 화면 잠금 권한이 풀려요. `STPC_SIGN_IDENTITY="인증서 이름"`을 앞에 붙이면 키체인의 코드 서명 인증서로 서명해요. 자체 서명 인증서도 되지만 Apple 공증을 대신하지는 않아요.
- **배포**: `Info.plist` 버전과 같은 `macos-v<버전>` 태그를 푸시하면 검사를 거쳐 사전 릴리스 **초안**을 만들어요.
