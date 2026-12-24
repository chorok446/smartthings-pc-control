import Foundation

// A standalone test for Command Line Tools installations without XCTest.
// Each phase starts a new process. The controller uses this executable as
// its fake agent, so the test never binds a port or touches the real Keychain.
@main
struct ControlPreferences {
    static let fixture = "test-only-secret-123"

    static func fakeAgent() throws {
        guard let line = readLine() else { exit(1) }
        let settings = try JSONSerialization.jsonObject(with: Data(line.utf8)) as! [String: Any]
        let power = settings["allowPower"] as! Bool
        let report = ["awake": false, "sleepDisabled": false,
                      "lastCommand": power ? "power-on" : "power-off"] as [String: Any]
        var bytes = try JSONSerialization.data(withJSONObject: report)
        bytes.append(10)
        FileHandle.standardOutput.write(bytes)
        while let command = readLine() {
            guard command == "lock-allowed" else { continue }
            let next = ["awake": false, "sleepDisabled": false, "lastCommand": command] as [String: Any]
            var bytes = try JSONSerialization.data(withJSONObject: next)
            bytes.append(10)
            FileHandle.standardOutput.write(bytes)
        }
    }

    @MainActor static func waitForIdle(_ controller: Controller) async throws {
        for _ in 0..<300 {
            if !controller.busy { return }
            try await Task.sleep(for: .milliseconds(20))
        }
        fatalError("Agent did not settle")
    }

    @MainActor static func main() async throws {
        let executable = Bundle.main.executableURL!
        let args = CommandLine.arguments
        if ProcessInfo.processInfo.environment["STPC_PREFERENCE_TEST_AGENT"] == "1" {
            try fakeAgent()
            return
        }
        if args.count == 1 {
            let suite = "PCControlTests." + UUID().uuidString
            defer { UserDefaults.standard.removePersistentDomain(forName: suite) }
            for phase in ["start", "missing", "denied", "resume", "off", "resumeWithoutPower", "lockGranted", "saveError"] {
                let proc = Process()
                proc.executableURL = executable
                proc.arguments = [suite, phase]
                try proc.run()
                proc.waitUntilExit()
                precondition(proc.terminationStatus == 0, "Failed phase: " + phase)
                print("passed:", phase)
            }
            return
        }
        let defaults = UserDefaults(suiteName: args[1])!
        let phase = args[2]
        setenv("STPC_PREFERENCE_TEST_AGENT", "1", 1)
        var writes = 0
        var granted = false
        let controller = Controller(defaults: defaults, agentURL: executable, readSecret: {
            if phase == "denied" { throw CocoaError(.fileReadNoPermission) }
            return phase == "start" || phase == "missing" ? nil : fixture
        }, saveSecret: { secret in
            if phase == "saveError" { throw CocoaError(.fileWriteNoPermission) }
            precondition(secret == fixture)
            writes += 1
        }, lockAllowed: false, lockCheck: { granted }, lockPoll: .milliseconds(50))
        try await waitForIdle(controller)
        switch phase {
        case "start":
            precondition(!controller.active && !controller.allowPower)
            controller.allowPower = true
            controller.secret = fixture
            controller.start()
            try await waitForIdle(controller)
            precondition(controller.active && writes == 1)
            // Exit without pressing Stop, like quitting the app.
        case "missing", "denied":
            precondition(!controller.active && controller.message != nil && writes == 0)
        case "resume":
            precondition(controller.allowPower && controller.current?.lastCommand == "power-on" && writes == 0)
            controller.stop()
            try await waitForIdle(controller)
            precondition(!controller.active && controller.allowPower)
        case "off":
            precondition(!controller.active && controller.allowPower)
            controller.allowPower = false
            controller.start()
            try await waitForIdle(controller)
            precondition(controller.active)
        case "resumeWithoutPower":
            precondition(!controller.allowPower && controller.current?.lastCommand == "power-off")
            controller.stop()
            try await waitForIdle(controller)
        case "lockGranted":
            // Granted in System Settings while the app runs without a window.
            controller.start()
            try await waitForIdle(controller)
            precondition(controller.active && !controller.lockAllowed)
            granted = true
            for _ in 0..<300 where controller.current?.lastCommand != "lock-allowed" {
                try await Task.sleep(for: .milliseconds(20))
            }
            precondition(controller.lockAllowed && controller.current?.lastCommand == "lock-allowed")
            controller.stop()
            try await waitForIdle(controller)
        case "saveError":
            precondition(!controller.active)
            controller.secret = fixture + "-changed"
            controller.start()
            try await waitForIdle(controller)
            precondition(controller.active && controller.message != nil && !defaults.bool(forKey: "resumeRemoteControl"))
        default:
            fatalError("Unexpected test phase")
        }
        precondition(!defaults.dictionaryRepresentation().values.contains { ($0 as? String)?.contains(fixture) == true })
    }
}
