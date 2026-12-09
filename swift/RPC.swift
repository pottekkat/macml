import Foundation
import Synchronization

let protocolVersion = 1
let helperVersion = "0.1.1"

struct RPCError: Error, Encodable {
    static let parseError = -32700
    static let invalidRequest = -32600
    static let methodNotFound = -32601
    static let invalidParams = -32602
    static let internalError = -32603
    static let requestCancelled = -32800
    static let invalidInput = 1000
    static let unavailable = 1001
    static let frameworkError = 1002

    struct Details: Encodable {
        let domain: String
        let code: Int
    }

    let code: Int
    let message: String
    var data: Details?

    init(_ code: Int, _ message: String) {
        self.code = code
        self.message = message
    }

    init(native error: any Error) {
        let ns = error as NSError
        code = Self.frameworkError
        message = ns.localizedDescription
        data = Details(domain: ns.domain, code: ns.code)
    }
}

struct Head: Decodable {
    let id: Int64?
    let method: String
}

struct Envelope<Params: Decodable>: Decodable {
    let params: Params
}

struct CancelParams: Decodable {
    let id: Int64
}

typealias Handler = @Sendable (Data) async throws -> any Encodable & Sendable

func decodeParams<P: Decodable>(_ type: P.Type, from line: Data) throws -> P {
    do {
        return try JSONDecoder().decode(Envelope<P>.self, from: line).params
    } catch {
        throw RPCError(RPCError.invalidParams, "invalid params: \(error)")
    }
}

final class Output: Sendable {
    private let lock = Mutex(())

    private struct Success: Encodable {
        let jsonrpc = "2.0"
        let id: Int64
        let result: any Encodable & Sendable

        enum CodingKeys: String, CodingKey { case jsonrpc, id, result }

        func encode(to encoder: any Encoder) throws {
            var c = encoder.container(keyedBy: CodingKeys.self)
            try c.encode(jsonrpc, forKey: .jsonrpc)
            try c.encode(id, forKey: .id)
            try c.encode(result, forKey: .result)
        }
    }

    private struct Failure: Encodable {
        let jsonrpc = "2.0"
        let id: Int64?
        let error: RPCError

        enum CodingKeys: String, CodingKey { case jsonrpc, id, error }

        func encode(to encoder: any Encoder) throws {
            var c = encoder.container(keyedBy: CodingKeys.self)
            try c.encode(jsonrpc, forKey: .jsonrpc)
            try c.encode(id, forKey: .id)
            try c.encode(error, forKey: .error)
        }
    }

    func reply(_ id: Int64, result: any Encodable & Sendable) {
        do {
            try write(Success(id: id, result: result))
        } catch {
            reply(id, error: RPCError(RPCError.internalError, "encode result: \(error)"))
        }
    }

    func reply(_ id: Int64?, error: RPCError) {
        try? write(Failure(id: id, error: error))
    }

    private func write(_ value: some Encodable) throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = .withoutEscapingSlashes
        var data = try encoder.encode(value)
        data.append(0x0A)
        lock.withLock { _ in
            data.withUnsafeBytes { bytes in
                var offset = 0
                while offset < bytes.count {
                    let n = Darwin.write(
                        STDOUT_FILENO, bytes.baseAddress! + offset, bytes.count - offset)
                    if n < 0 {
                        if errno == EINTR { continue }
                        exit(0)
                    }
                    offset += n
                }
            }
        }
    }
}

final class Requests: Sendable {
    private let tasks = Mutex([Int64: Task<Void, Never>]())

    func start(_ id: Int64, _ body: @escaping @Sendable () async -> Void) {
        tasks.withLock { tasks in
            tasks[id] = Task {
                await body()
                self.tasks.withLock { _ = $0.removeValue(forKey: id) }
            }
        }
    }

    func cancel(_ id: Int64) {
        tasks.withLock { $0[id]?.cancel() }
    }
}

func inputLines() -> AsyncStream<Data> {
    AsyncStream { continuation in
        Thread.detachNewThread {
            var buffer = Data()
            var chunk = [UInt8](repeating: 0, count: 1 << 16)
            while true {
                let n = Darwin.read(STDIN_FILENO, &chunk, chunk.count)
                if n < 0 && errno == EINTR { continue }
                if n <= 0 { break }
                // Only the new bytes can hold a newline, so a long message is
                // scanned once rather than once per read.
                var start = 0
                while let i = chunk[start..<n].firstIndex(of: 0x0A) {
                    buffer.append(contentsOf: chunk[start..<i])
                    continuation.yield(buffer)
                    buffer = Data()
                    start = i + 1
                }
                buffer.append(contentsOf: chunk[start..<n])
            }
            continuation.finish()
        }
    }
}

func serve(_ handlers: [String: Handler]) async {
    let output = Output()
    let requests = Requests()
    for await line in inputLines() where !line.isEmpty {
        guard let head = try? JSONDecoder().decode(Head.self, from: line) else {
            output.reply(nil, error: RPCError(RPCError.parseError, "malformed message"))
            continue
        }
        if head.method == "$/cancelRequest" {
            if let params = try? decodeParams(CancelParams.self, from: line) {
                requests.cancel(params.id)
            }
            continue
        }
        guard let id = head.id else { continue }
        guard let handler = handlers[head.method] else {
            output.reply(
                id, error: RPCError(RPCError.methodNotFound, "unknown method \(head.method)"))
            continue
        }
        requests.start(id) {
            do {
                let result = try await handler(line)
                if Task.isCancelled {
                    output.reply(
                        id, error: RPCError(RPCError.requestCancelled, "request cancelled"))
                } else {
                    output.reply(id, result: result)
                }
            } catch let error as RPCError {
                output.reply(id, error: error)
            } catch {
                if Task.isCancelled || error is CancellationError {
                    output.reply(
                        id, error: RPCError(RPCError.requestCancelled, "request cancelled"))
                } else {
                    output.reply(id, error: RPCError(native: error))
                }
            }
        }
    }
}
