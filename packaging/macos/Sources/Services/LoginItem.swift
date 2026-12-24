import ServiceManagement
import SwiftUI

enum LoginItem {
    static var status: SMAppService.Status { SMAppService.mainApp.status }

    static func setEnabled(_ enabled: Bool) throws {
        let app = SMAppService.mainApp
        if enabled {
            if app.status != .enabled && app.status != .requiresApproval {
                try app.register()
            }
        } else if app.status == .enabled || app.status == .requiresApproval {
            try app.unregister()
        }
    }

    // Installation and diagnostics must not open the Keychain or start a
    // second agent when the user is already running a previous build.
    static func configure(_ arguments: [String]) -> Int32 {
        do {
            switch arguments {
            case ["enable"]: try setEnabled(true)
            case ["disable"]: try setEnabled(false)
            case ["status"]: break
            default:
                print("Usage: PCControl --login-item enable|disable|status")
                return 64
            }
            let current = status
            switch current {
            case .enabled: print("enabled")
            case .requiresApproval: print("requiresApproval")
            case .notRegistered: print("notRegistered")
            case .notFound: print("notFound")
            @unknown default: print("unknown")
            }
            if arguments == ["enable"] && current != .enabled { return 1 }
            if arguments == ["disable"] && current != .notRegistered { return 1 }
            return 0
        } catch {
            print("Login item: \(error)")
            return 1
        }
    }
}

@MainActor
private final class LoginItemModel: ObservableObject {
    @Published var status = LoginItem.status
    @Published var failure: String?

    func update(_ enabled: Bool) {
        failure = nil
        do {
            try LoginItem.setEnabled(enabled)
        } catch {
            failure = String(localized: "로그인 항목을 변경하지 못했습니다. \(error.localizedDescription)")
        }
        status = LoginItem.status
        if enabled && status == .requiresApproval { SMAppService.openSystemSettingsLoginItems() }
    }
}

struct LoginItemSection: View {
    @Environment(\.scenePhase) private var phase
    @StateObject private var model = LoginItemModel()

    var body: some View {
        Section {
            Toggle(isOn: Binding(get: { model.status == .enabled }, set: model.update)) {
                Label("로그인 시 자동 실행", systemImage: "person.crop.circle")
            }
            .toggleStyle(.switch)
            if model.status == .requiresApproval {
                Button("시스템 설정에서 로그인 항목 허용") {
                    SMAppService.openSystemSettingsLoginItems()
                }
            }
        } footer: {
            if let failure = model.failure {
                Text(failure).foregroundStyle(.orange)
            } else {
                Text("이 Mac에 로그인하면 앱이 열립니다. 원격 제어를 꺼 두면 자동으로 켜지지 않습니다.")
            }
        }
        .onChange(of: phase) { _, phase in
            if phase == .active { model.status = LoginItem.status }
        }
    }

}
