// swift-tools-version: 5.10
import PackageDescription

let package = Package(
    name: "PCControl",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "PCControl", path: "Sources")]
)
