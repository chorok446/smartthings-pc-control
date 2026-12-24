import SwiftUI
import Carbon.HIToolbox

@main
enum EntryPoint {
    @MainActor static func main() {
        if CommandLine.arguments.dropFirst().first == "--login-item" {
            exit(LoginItem.configure(Array(CommandLine.arguments.dropFirst(2))))
        }
        if CommandLine.arguments.dropFirst().elementsEqual(["--lock-permission"]) {
            exit(CGPreflightPostEventAccess() ? EXIT_SUCCESS : EXIT_FAILURE)
        }
        if CommandLine.arguments.dropFirst().elementsEqual(["--lock-screen"]) {
            // No GUI, Keychain or permission prompt in response to a remote command.
            guard CGPreflightPostEventAccess(),
                  let source = CGEventSource(stateID: .combinedSessionState),
                  let down = CGEvent(keyboardEventSource: source, virtualKey: CGKeyCode(kVK_ANSI_Q), keyDown: true),
                  let up = CGEvent(keyboardEventSource: source, virtualKey: CGKeyCode(kVK_ANSI_Q), keyDown: false)
            else { exit(EXIT_FAILURE) }
            down.flags = [.maskControl, .maskCommand]
            up.flags = down.flags
            down.post(tap: .cghidEventTap)
            up.post(tap: .cghidEventTap)
            return
        }
        PCControlApp.main()
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }
}

struct PCControlApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    private let controller = Controller()

    var body: some Scene {
        WindowGroup("SmartThings PC Control", id: "main") {
            ContentView(controller: controller)
        }
        .defaultSize(width: 600, height: 665)
        .windowResizability(.contentSize)
        .commands { CommandGroup(replacing: .newItem) {} }

        MenuBarExtra("PC Control", systemImage: controller.active ? "desktopcomputer" : "power") {
            ControlMenu(controller: controller)
        }
    }
}

private struct ControlMenu: View {
    @Environment(\.openWindow) private var openWindow
    let controller: Controller

    var body: some View {
        Text(controller.active ? "원격 제어 켜짐" : "원격 제어 꺼짐")
        if let command = controller.current?.scheduled {
            Button("\(Snapshot.action(command)) 예약 취소") { controller.send("cancel") }
        }
        if controller.current?.awake == true {
            Button("잠자기 방지 해제") { controller.send("awakeoff") }
        }
        if controller.active {
            Button("원격 제어 끄기") { controller.stop() }.disabled(controller.busy)
        }
        Divider()
        Button("PC Control 열기") {
            NSApp.activate(ignoringOtherApps: true)
            if let window = NSApp.windows.first(where: { $0.canBecomeMain && $0.isVisible }) {
                window.makeKeyAndOrderFront(nil)
            } else {
                openWindow(id: "main")
            }
        }
        Button("앱 종료") { NSApplication.shared.terminate(nil) }.keyboardShortcut("q")
    }
}
