import SwiftUI

struct ContentView: View {
    @Bindable var controller: Controller
    @Environment(\.scenePhase) private var phase

    private var title: String {
        if controller.busy { return controller.active ? String(localized: "제어 중지 중…") : String(localized: "서비스 시작 중…") }
        guard let state = controller.current else { return String(localized: "원격 제어 꺼짐") }
        if state.hub != nil { return String(localized: "허브 연결됨") }
        if state.searchIP != nil { return String(localized: "기기 검색 요청 수신") }
        return state.interfaces == nil ? String(localized: "네트워크 확인 필요") : String(localized: "허브 연결 대기 중")
    }

    private var detail: String {
        guard let state = controller.current else { return String(localized: "같은 네트워크의 SmartThings 허브로 이 Mac을 제어하세요.") }
        if let hub = state.hub { return String(localized: "최근 접속한 허브  \(hub)") }
        if state.searchIP != nil { return String(localized: "기기가 보이면 SmartThings 설정에 시크릿을 입력하세요.") }
        if state.interfaces != nil { return String(localized: "SmartThings 앱에서 주변 기기 검색을 시작하세요.") }
        return String(localized: "로컬 네트워크 접근을 허용한 뒤 ‘검색 수신 재시작’을 누르세요.")
    }

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 14) {
                Image(nsImage: NSApp.applicationIconImage)
                    .resizable().frame(width: 58, height: 58)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 5) {
                    Text(title).font(.title2.bold())
                    Text(detail).font(.callout).foregroundStyle(.secondary).textSelection(.enabled)
                }
                Spacer()
                Button(controller.active ? "제어 끄기" : "제어 켜기") {
                    if controller.active { controller.stop() } else { controller.start() }
                }
                .controlSize(.large)
                .buttonStyle(.borderedProminent)
                .disabled(controller.busy || !controller.validSecret)
            }
            .padding(.horizontal, 22).padding(.vertical, 16)
            Divider()
            Form {
                if let message = controller.message {
                    Label(message, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
                }
                if let state = controller.current {
                    ActivitySection(state: state, send: controller.send)
                }
                Section {
                    LabeledContent {
                        Text(verbatim: "\(Host.current().localizedName ?? "Mac") · \(controller.id.prefix(8))")
                            .lineLimit(1).textSelection(.enabled)
                    } label: { Label("이 Mac", systemImage: "desktopcomputer") }
                    if let state = controller.current {
                        ForEach(state.interfaces ?? [], id: \.name) { address in
                            LabeledContent(address.label) {
                                Text(address.ip).monospacedDigit().textSelection(.enabled)
                            }
                        }
                        HStack {
                            Label("최근 PC Control 검색", systemImage: "antenna.radiowaves.left.and.right")
                            Spacer()
                            if let ip = state.searchIP, let at = state.searchAt {
                                Text(ip).textSelection(.enabled)
                                Text(Date(timeIntervalSince1970: TimeInterval(at)), style: .time)
                                    .foregroundStyle(.secondary)
                            } else {
                                Text("요청 없음").foregroundStyle(.secondary)
                            }
                            Button(controller.rediscovering ? "다시 여는 중…" : "검색 수신 재시작") {
                                controller.rediscover()
                            }
                            .disabled(controller.busy || controller.rediscovering)
                            .help("실행 중인 예약은 그대로 두고 기기 검색만 다시 시작합니다.")
                        }
                    }
                    SecretRow(controller: controller)
                    LabeledContent {
                        TextField("허용할 허브 IP", text: $controller.hub, prompt: Text("선택 사항"))
                            .labelsHidden()
                            .textFieldStyle(.plain)
                            .multilineTextAlignment(.trailing)
                            .frame(width: 175)
                            .accessibilityLabel("허용할 허브 IP")
                            .disabled(controller.active || controller.busy)
                    } label: { Label("허용할 허브 IP", systemImage: "network") }
                } header: {
                    Text("SmartThings 연결")
                } footer: {
                    Text(controller.validSecret
                         ? "시크릿은 키체인에 저장됩니다. 허브 IP를 비우면 같은 사설망에서 시크릿을 아는 기기가 제어할 수 있습니다."
                         : "시크릿은 공백을 제외한 영문, 숫자, 기호 12~64자로 입력하세요.")
                        .foregroundStyle(controller.validSecret ? Color.secondary : .red)
                }
                Section {
                    Toggle(isOn: $controller.immediateSleep) {
                        Label("잠자기만 즉시 실행", systemImage: "moon")
                    }
                    .toggleStyle(.switch)
                    .disabled(controller.active || controller.busy)
                    Toggle(isOn: $controller.allowPower) {
                        Label("종료 및 재시동 허용", systemImage: "power")
                    }
                    .toggleStyle(.switch)
                    .disabled(controller.active || controller.busy)
                } footer: {
                    Text([
                        controller.immediateSleep ? String(localized: "기본 절전 명령은 즉시 실행합니다.") : String(localized: "기본 절전 명령은 5분 뒤 실행합니다."),
                        controller.allowPower ? String(localized: "종료·재시동은 기본 5분 뒤 실행합니다.") : nil,
                        String(localized: "허브에서 실행 시점을 지정하면 해당 설정을 따릅니다."),
                    ].compactMap { $0 }.joined(separator: " "))
                }
                Section {
                    HStack {
                        Label("화면 잠금", systemImage: "lock")
                        Spacer()
                        if controller.lockAllowed {
                            Label("입력 허용됨", systemImage: "checkmark.circle").foregroundStyle(.secondary)
                        } else {
                            Button("잠금 권한 요청") { controller.requestLockPermission() }
                        }
                    }
                } footer: {
                    if !controller.lockAllowed {
                        Text("Control–Command–Q를 보내려면 입력 권한이 필요합니다. 이 권한은 다른 앱에도 입력을 보낼 수 있으므로 신뢰하는 앱에만 허용하세요.")
                    }
                }
                LoginItemSection()
                if controller.current?.hub == nil { ConnectionGuide() }
            }
            .formStyle(.grouped)
            Divider()
            HStack {
                Label("앱을 다시 열면 마지막 제어 설정을 복원합니다.", systemImage: "arrow.clockwise")
                Spacer()
                Link("드라이버 설치 ↗", destination: URL(string: "https://bestow-regional.api.smartthings.com/invite/Kr2zNWYgpp2A")!)
            }
            .font(.callout).foregroundStyle(.secondary)
            .padding(.horizontal, 22).padding(.vertical, 14)
        }
        .frame(minWidth: 540, idealWidth: 570, maxWidth: 680, minHeight: 640, idealHeight: 665, maxHeight: 850)
        .onChange(of: phase) { _, phase in
            if phase == .active { controller.refreshLockPermission() }
        }
    }
}

private struct ActivitySection: View {
    let state: Snapshot
    let send: (String) -> Void

    var body: some View {
        if state.sleepDisabled {
            Label("macOS가 모든 잠자기를 차단하고 있습니다(SleepDisabled = 1). 자동 잠자기 타이머와 별개입니다.",
                  systemImage: "moon.zzz").foregroundStyle(.orange)
        }
        if let name = state.failed, !(name == "suspend" && state.sleepDisabled) {
            Label(failureMessage(name), systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
        }
        if let name = state.lastCommand, let time = state.lastAt {
            LabeledContent("최근 수신 명령") {
                Text(state.rejected == true ? String(localized: "\(Snapshot.action(name)) · 차단됨") : Snapshot.action(name))
                    .foregroundStyle(state.rejected == true ? Color.orange : Color.primary)
                Text(Date(timeIntervalSince1970: TimeInterval(time)), style: .time)
                    .foregroundStyle(.secondary)
            }
        }
        if let command = state.scheduled, let time = state.at {
            HStack {
                Label("\(Snapshot.action(command)) 예정", systemImage: "timer")
                Spacer()
                Text(Date(timeIntervalSince1970: TimeInterval(time)), style: .timer).monospacedDigit()
                Button("예약 취소") { send("cancel") }
            }
            if ["suspend", "shutdown", "restart"].contains(command) {
                Text("실행 대기 중에는 허브가 잠금 등 다른 명령을 보류할 수 있습니다.")
                    .font(.callout).foregroundStyle(.secondary)
            }
        }
        if state.awake {
            HStack {
                Label("잠자기 방지 중", systemImage: "moon.zzz")
                Spacer()
                Button("해제") { send("awakeoff") }
            }
        }
    }

    private func failureMessage(_ name: String) -> String {
        switch name {
        case "lock": return String(localized: "화면 잠금 요청 실패 · 아래에서 잠금 권한을 확인하세요.")
        case "suspend": return String(localized: "마지막 잠자기 요청 실패 · Mac의 잠자기 설정을 확인하세요.")
        case "shutdown", "restart":
            return String(localized: "\(Snapshot.action(name)) 실패 · 개인정보 보호 및 보안 → 자동화에서 System Events 권한을 확인하세요.")
        default: return String(localized: "\(Snapshot.action(name)) 요청을 실행하지 못했습니다.")
        }
    }
}

private struct ConnectionGuide: View {
    var body: some View {
        Section("처음 연결할 때") {
            VStack(alignment: .leading, spacing: 10) {
                Label("허브에 PC Control 드라이버를 설치하고 위에서 제어를 켜세요.", systemImage: "1.circle.fill")
                Label("SmartThings 앱에서 기기 추가 → 주변 기기 검색을 선택하세요.", systemImage: "2.circle.fill")
                Label("찾은 기기의 설정에 이 Mac의 시크릿을 입력하세요.", systemImage: "3.circle.fill")
            }
            .labelStyle(.titleAndIcon)
            .foregroundStyle(.primary, Color.accentColor)
            .padding(.vertical, 4)
        }
    }
}
