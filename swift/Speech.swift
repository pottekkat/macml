import AVFoundation
import Foundation
import Speech

struct TranscribeParams: Decodable {
    let path: String
    let locale: String?
}

struct TranscribedWord: Encodable {
    let text: String
    let start: Double
    let end: Double
    let confidence: Double
}

struct TranscribedSegment: Encodable {
    let text: String
    let start: Double
    let end: Double
    let words: [TranscribedWord]
}

struct TranscribeResult: Encodable {
    let text: String
    let locale: String
    let segments: [TranscribedSegment]
}

struct SpeechLocaleParams: Decodable {
    let locale: String?
}

struct SpeechStatusResult: Encodable {
    let status: String
}

struct SpeechLocalesResult: Encodable {
    let locales: [String]
}

struct Empty: Encodable {}

func supportedSpeechLocale(_ identifier: String?) async -> Locale? {
    let locale = identifier.flatMap { $0.isEmpty ? nil : Locale(identifier: $0) } ?? .current
    return await SpeechTranscriber.supportedLocale(equivalentTo: locale)
}

func speechLocale(_ identifier: String?) async throws -> Locale {
    guard let locale = await supportedSpeechLocale(identifier) else {
        throw RPCError(RPCError.invalidInput, "unsupported locale \(identifier ?? "")")
    }
    return locale
}

func isInstalled(_ locale: Locale) async -> Bool {
    let name = locale.identifier(.bcp47)
    return await SpeechTranscriber.installedLocales.contains { $0.identifier(.bcp47) == name }
}

func transcriber(_ locale: Locale) -> SpeechTranscriber {
    SpeechTranscriber(
        locale: locale, transcriptionOptions: [], reportingOptions: [],
        attributeOptions: [.audioTimeRange, .transcriptionConfidence])
}

func trimmed(_ characters: some StringProtocol) -> String {
    characters.trimmingCharacters(in: .whitespacesAndNewlines)
}

func segment(_ result: SpeechTranscriber.Result) -> TranscribedSegment {
    var words: [TranscribedWord] = []
    for run in result.text.runs {
        let text = trimmed(String(result.text[run.range].characters))
        guard !text.isEmpty, let range = run.audioTimeRange else { continue }
        words.append(
            TranscribedWord(
                text: text, start: range.start.seconds, end: range.end.seconds,
                confidence: run.transcriptionConfidence ?? 0))
    }
    return TranscribedSegment(
        text: trimmed(String(result.text.characters)), start: result.range.start.seconds,
        end: result.range.end.seconds, words: words)
}

let transcribe: Handler = { line in
    let params = try decodeParams(TranscribeParams.self, from: line)
    let locale = try await speechLocale(params.locale)
    let module = transcriber(locale)
    let name = locale.identifier(.bcp47)
    guard await isInstalled(locale) else {
        throw RPCError(RPCError.unavailable, "the speech model for \(name) is not installed")
    }
    guard FileManager.default.isReadableFile(atPath: params.path) else {
        throw RPCError(RPCError.invalidInput, "cannot read \(params.path)")
    }
    let file: AVAudioFile
    do {
        file = try AVAudioFile(forReading: URL(fileURLWithPath: params.path))
    } catch {
        throw RPCError(RPCError.invalidInput, "cannot read \(params.path) as audio")
    }

    let analyzer = SpeechAnalyzer(modules: [module])
    async let collected = module.results.reduce(into: [TranscribedSegment]()) {
        $0.append(segment($1))
    }
    do {
        if let end = try await analyzer.analyzeSequence(from: file) {
            try await analyzer.finalizeAndFinish(through: end)
        } else {
            await analyzer.cancelAndFinishNow()
        }
    } catch {
        await analyzer.cancelAndFinishNow()
        throw RPCError(native: error)
    }
    let segments = try await collected
    try Task.checkCancellation()
    let text = segments.map(\.text).filter { !$0.isEmpty }.joined(separator: " ")
    return TranscribeResult(text: text, locale: name, segments: segments)
}

let speechStatus: Handler = { line in
    let params = try decodeParams(SpeechLocaleParams.self, from: line)
    guard let locale = await supportedSpeechLocale(params.locale) else {
        return SpeechStatusResult(status: "unsupported")
    }
    if await isInstalled(locale) {
        return SpeechStatusResult(status: "installed")
    }
    let status =
        switch await AssetInventory.status(forModules: [transcriber(locale)]) {
        case .installed: "installed"
        case .downloading: "downloading"
        case .supported: "supported"
        default: "unsupported"
        }
    return SpeechStatusResult(status: status)
}

let speechInstall: Handler = { line in
    let params = try decodeParams(SpeechLocaleParams.self, from: line)
    let module = transcriber(try await speechLocale(params.locale))
    do {
        if let request = try await AssetInventory.assetInstallationRequest(supporting: [module]) {
            try await request.downloadAndInstall()
        }
    } catch {
        throw RPCError(native: error)
    }
    try Task.checkCancellation()
    return Empty()
}

let speechLocales: Handler = { _ in
    let locales = await SpeechTranscriber.supportedLocales
    return SpeechLocalesResult(locales: locales.map { $0.identifier(.bcp47) }.sorted())
}
