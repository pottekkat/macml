import Foundation
import Synchronization

struct ServeParams: Decodable {
    let socket: String
}

let fmPath = "/usr/bin/fm"

// The fm servers this helper started. They stop when the helper exits, so a
// server never outlives the Go program that asked for it.
let servers = Mutex<[(process: Process, socket: String)]>([])

func stopServers() {
    let running = servers.withLock { $0 }
    for server in running where server.process.isRunning {
        server.process.terminate()
    }
    for server in running {
        server.process.waitUntilExit()
        // Go made the socket's directory for this server alone; rmdir
        // leaves it if anything else is in it.
        rmdir((server.socket as NSString).deletingLastPathComponent)
    }
}

let startServer: Handler = { line in
    let params = try decodeParams(ServeParams.self, from: line)
    guard FileManager.default.isExecutableFile(atPath: fmPath) else {
        throw RPCError(RPCError.unavailable, "\(fmPath) not found; it ships with macOS 27")
    }
    let stderr = Pipe()
    let output = Mutex(Data())
    stderr.fileHandleForReading.readabilityHandler = { handle in
        let data = handle.availableData
        output.withLock { $0 = ($0 + data).suffix(4096) }
    }
    let process = Process()
    process.executableURL = URL(filePath: fmPath)
    process.arguments = ["serve", "--socket", params.socket]
    process.standardInput = FileHandle.nullDevice
    process.standardOutput = FileHandle.nullDevice
    process.standardError = stderr
    do {
        try servers.withLock {
            try process.run()
            $0.append((process, params.socket))
        }
    } catch {
        throw RPCError(native: error)
    }

    while !FileManager.default.fileExists(atPath: params.socket) {
        guard process.isRunning else {
            process.waitUntilExit()
            let message = output.withLock { String(decoding: $0, as: UTF8.self) }
                .trimmingCharacters(in: .whitespacesAndNewlines)
            throw RPCError(
                RPCError.unavailable,
                "fm serve exited with status \(process.terminationStatus)"
                    + (message.isEmpty ? "" : ": \(message)"))
        }
        do {
            try await Task.sleep(for: .milliseconds(20))
        } catch {
            process.terminate()
            process.waitUntilExit()
            throw error
        }
    }
    return Empty()
}
