import SwiftUI

struct SecretRow: View {
    @Bindable var controller: Controller

    var body: some View {
        LabeledContent {
            HStack(spacing: 10) {
                Group {
                    if controller.revealing {
                        TextField("시크릿", text: $controller.secret)
                    } else {
                        SecureField("시크릿", text: $controller.secret)
                    }
                }
                .labelsHidden()
                .textFieldStyle(.plain)
                .frame(maxWidth: 270)
                .font(.system(.body, design: .monospaced))
                .multilineTextAlignment(.trailing)
                .disabled(controller.active || controller.busy)
                Button(controller.revealing ? "숨기기" : "보기", systemImage: controller.revealing ? "eye.slash" : "eye") {
                    controller.revealing.toggle()
                }
                .help(controller.revealing ? "시크릿 숨기기" : "시크릿 보기")
                Button("시크릿 복사", systemImage: controller.copied ? "checkmark" : "doc.on.doc") {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(controller.secret, forType: .string)
                    controller.copied = true
                }
                .help("시크릿 복사")
                .disabled(!controller.validSecret)
                .task(id: controller.copied) {
                    guard controller.copied else { return }
                    try? await Task.sleep(for: .seconds(2))
                    controller.copied = false
                }
                Button("새 시크릿 만들기", systemImage: "arrow.clockwise") {
                    controller.secret = Controller.generate()
                    controller.copied = false
                }
                .help("새 시크릿 만들기")
                .disabled(controller.active || controller.busy)
            }
            .labelStyle(.iconOnly).buttonStyle(.borderless)
        } label: {
            Label("시크릿", systemImage: "key")
        }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didResignActiveNotification)) { _ in
            controller.revealing = false
        }
    }
}
