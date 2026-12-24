import AppKit
import Foundation
import Observation
import SystemConfiguration

struct LocalAddress: Decodable {
    let name: String
    let ip: String

    private static let labels: [String: String] = {
        var labels: [String: String] = [:]
        for item in SCNetworkInterfaceCopyAll() as? [SCNetworkInterface] ?? [] {
            if let bsd = SCNetworkInterfaceGetBSDName(item) as String?,
               let label = SCNetworkInterfaceGetLocalizedDisplayName(item) as String? {
                labels[bsd] = label
            }
        }
        return labels
    }()

    var label: String { Self.labels[name] ?? name }
}

struct Snapshot: Decodable {
    var error: String?
    var interfaces: [LocalAddress]?
    var searchIP: String?
    var searchAt: Int64?
    var hub: String?
    var failed: String?
    var sleepDisabled = false
    var lastCommand: String?
    var lastAt: Int64?
    var rejected: Bool?
    var scheduled: String?
    var at: Int64?
    var awake = false

    static func action(_ command: String) -> String {
        switch command {
        case "shutdown": String(localized: "종료")
        case "restart": String(localized: "재시동")
        case "suspend": String(localized: "잠자기")
        case "lock": String(localized: "화면 잠금")
        case "turnscreenon": String(localized: "화면 켜기")
        case "turnscreenoff": String(localized: "화면 끄기")
        default: command
        }
    }
}

private struct Settings: Encodable {
    let id, secret, hub: String
    let allowPower: Bool
    let lockAllowed: Bool
    let immediateSleep: Bool
}

@MainActor @Observable
final class Controller {
    let id: String
    var secret = ""
    var hub: String
    var allowPower: Bool {
        didSet { defaults.set(allowPower, forKey: "allowPower") }
    }
    var immediateSleep = false
    private(set) var lockAllowed = false
    var revealing = false
    var copied = false
    var rediscovering = false
    private(set) var current: Snapshot?
    private(set) var busy = false
    private(set) var message: String?
    private let defaults: UserDefaults
    private let agentURL: URL?
    private let saveSecret: (String) throws -> Void
    private let lockCheck: () async -> Bool?
    @ObservationIgnored private var savedSecret: String?
    @ObservationIgnored private var process: Process?
    @ObservationIgnored private var input: FileHandle?
    @ObservationIgnored private var wakeObserver: NSObjectProtocol?

    var active: Bool { current != nil }
    var validSecret: Bool {
        (12...64).contains(secret.utf8.count) && secret.utf8.allSatisfy { (33...126).contains($0) }
    }

    init(defaults: UserDefaults = .standard,
         agentURL: URL? = Bundle.main.url(forAuxiliaryExecutable: "stpc-agent"),
         readSecret: () throws -> String? = SecretStore.read,
         saveSecret: @escaping (String) throws -> Void = SecretStore.save,
         lockAllowed: Bool = CGPreflightPostEventAccess(),
         lockCheck: @escaping () async -> Bool? = Controller.checkLockPermission,
         lockPoll: Duration = .seconds(10)) {
        self.defaults = defaults
        self.agentURL = agentURL
        self.saveSecret = saveSecret
        self.lockCheck = lockCheck
        let savedID = defaults.string(forKey: "deviceID")
        id = savedID ?? UUID().uuidString.lowercased()
        hub = defaults.string(forKey: "hub") ?? ""
        allowPower = defaults.bool(forKey: "allowPower")
        immediateSleep = defaults.bool(forKey: "immediateSleep")
        self.lockAllowed = lockAllowed
        do {
            savedSecret = try readSecret()
            secret = savedSecret ?? Self.generate()
        } catch {
            message = String(localized: "키체인에서 시크릿을 읽을 수 없습니다. 키체인 접근을 확인해 주세요.")
        }
        wakeObserver = NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didWakeNotification, object: nil, queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.send("wake") }
        }
        // Permission is granted in System Settings, often with our window closed.
        // Revocation needs no polling: the lock helper checks again itself.
        Task { [weak self] in
            while let self {
                if !self.lockAllowed { await self.updateLockPermission() }
                try? await Task.sleep(for: lockPoll)
            }
        }
        // Resume only an existing pairing, never a freshly generated secret.
        if defaults.bool(forKey: "resumeRemoteControl") {
            if savedID != nil, savedSecret != nil, validSecret {
                start()
            } else if message == nil {
                message = String(localized: "저장된 연결 정보를 확인할 수 없어 제어를 시작하지 않았습니다. 시크릿을 확인해 주세요.")
            }
        }
    }

    static func generate() -> String {
        let alphabet = Array("ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789")
        return String((0..<20).map { _ in alphabet.randomElement()! })
    }

    func refreshLockPermission() {
        Task { await updateLockPermission() }
    }

    private func updateLockPermission() async {
        guard let granted = await lockCheck(), granted != lockAllowed else { return }
        lockAllowed = granted
        send(granted ? "lock-allowed" : "lock-denied")
    }

    /// CGPreflightPostEventAccess caches its first answer for the life of a
    /// process, so ask from a new one. Returns nil if the check could not run.
    private static func checkLockPermission() async -> Bool? {
        await withCheckedContinuation { done in
            let check = Process()
            check.executableURL = Bundle.main.executableURL
            check.arguments = ["--lock-permission"]
            check.terminationHandler = {
                done.resume(returning: $0.terminationReason == .exit ? $0.terminationStatus == EXIT_SUCCESS : nil)
            }
            do { try check.run() } catch { done.resume(returning: nil) }
        }
    }

    func requestLockPermission() {
        // Only a local click can initiate a request for input access.
        _ = CGRequestPostEventAccess()
        refreshLockPermission()
    }

    func start() {
        guard process == nil, validSecret, !busy else { return }
        let hub = hub.trimmingCharacters(in: .whitespacesAndNewlines)
        let settings = Settings(id: id, secret: secret, hub: hub, allowPower: allowPower,
                                lockAllowed: lockAllowed, immediateSleep: immediateSleep)
        let child = Process()
        child.executableURL = agentURL
        let stdin = Pipe()
        let stdout = Pipe()
        child.standardInput = stdin
        child.standardOutput = stdout
        message = nil
        busy = true
        do {
            guard child.executableURL != nil else { throw CocoaError(.fileNoSuchFile) }
            var bytes = try JSONEncoder().encode(settings)
            bytes.append(10)
            try child.run()
            process = child
            input = stdin.fileHandleForWriting
            try input?.write(contentsOf: bytes)
        } catch {
            if child.isRunning { child.terminate() }
            reset()
            message = String(localized: "제어 서비스를 실행할 수 없습니다. 앱을 다시 빌드해 주세요.")
            return
        }
        Task {
            do {
                for try await line in stdout.fileHandleForReading.bytes.lines {
                    guard process === child else { return }
                    let next = try JSONDecoder().decode(Snapshot.self, from: Data(line.utf8))
                    if let code = next.error {
                        message = code == "listen" ? String(localized: "TCP 5001 포트를 열 수 없습니다. 실행 중인 다른 PC Control을 종료한 뒤 다시 시도하세요.")
                            : String(localized: "허브 IP는 192.168.0.2 같은 사설 IPv4 주소로 입력해 주세요.")
                        break
                    }
                    if current == nil {
                        defaults.set(id, forKey: "deviceID")
                        defaults.set(hub, forKey: "hub")
                        defaults.set(settings.immediateSleep, forKey: "immediateSleep")
                        do {
                            if savedSecret != settings.secret {
                                try saveSecret(settings.secret)
                                savedSecret = settings.secret
                            }
                            defaults.set(true, forKey: "resumeRemoteControl")
                        } catch {
                            defaults.set(false, forKey: "resumeRemoteControl")
                            message = String(localized: "키체인에 저장하지 못해 다음 실행 시 자동으로 연결되지 않습니다. 같은 시크릿을 입력해 주세요.")
                        }
                    }
                    current = next
                    busy = false
                }
            } catch {
                message = String(localized: "제어 서비스의 응답을 읽을 수 없습니다.")
            }
            guard process === child else { return }
            if input != nil && message == nil { message = String(localized: "제어 서비스가 종료되었습니다.") }
            reset()
        }
    }

    func send(_ command: String) {
        do { try input?.write(contentsOf: Data((command + "\n").utf8)) }
        catch { message = String(localized: "제어 서비스에 명령을 보낼 수 없습니다.") }
    }

    func rediscover() {
        send("rediscover")
        rediscovering = true
        Task {
            try? await Task.sleep(for: .seconds(2))
            rediscovering = false
        }
    }

    func stop() {
        // Only the user's stop action opts out. Quitting closes the pipe
        // without changing this preference, including from the menu bar.
        defaults.set(false, forKey: "resumeRemoteControl")
        guard process != nil else { return }
        busy = true
        try? input?.close()
        input = nil
    }

    private func reset() {
        try? input?.close()
        input = nil
        process = nil
        current = nil
        busy = false
    }
}
