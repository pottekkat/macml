import Foundation

struct InitializeParams: Decodable {
    let protocolVersion: Int
}

struct InitializeResult: Encodable {
    let protocolVersion: Int
    let version: String
    let os: String
}

let handlers: [String: Handler] = [
    "initialize": { line in
        let params = try decodeParams(InitializeParams.self, from: line)
        guard params.protocolVersion == protocolVersion else {
            throw RPCError(
                RPCError.invalidRequest,
                "unsupported protocol version \(params.protocolVersion), want \(protocolVersion)")
        }
        return InitializeResult(
            protocolVersion: protocolVersion,
            version: helperVersion,
            os: ProcessInfo.processInfo.operatingSystemVersionString
        )
    },
    "vision.recognizeText": recognizeText,
    "vision.textLanguages": textLanguages,
    "translate.translate": translate,
    "translate.status": translationStatus,
    "translate.languages": translationLanguages,
    "speech.transcribe": transcribe,
    "speech.status": speechStatus,
    "speech.install": speechInstall,
    "speech.locales": speechLocales,
    "nl.detectLanguages": detectLanguages,
    "nl.entities": entities,
    "nl.tokenize": tokenize,
    "fm.serve": startServer,
]

await serve(handlers)
stopServers()
exit(0)
