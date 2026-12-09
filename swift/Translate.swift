import Foundation
import NaturalLanguage
import Translation

struct TranslateParams: Decodable {
    let texts: [String]
    let source: String?
    let target: String
    let strategy: String
}

struct TranslatedText: Encodable {
    let text: String
    let source: String
    let target: String
}

struct TranslateResult: Encodable {
    let translations: [TranslatedText]
}

struct StatusParams: Decodable {
    let source: String
    let target: String
    let strategy: String
}

struct StatusResult: Encodable {
    let status: String
}

struct LanguagesParams: Decodable {
    let strategy: String
}

struct LanguagesResult: Encodable {
    let languages: [String]
}

func sameLanguage(_ a: Locale.Language, _ b: Locale.Language) -> Bool {
    a.languageCode == b.languageCode && a.script == b.script
}

func detectLanguage(_ text: String) throws -> Locale.Language {
    let recognizer = NLLanguageRecognizer()
    recognizer.processString(text)
    guard let language = recognizer.dominantLanguage, language != .undetermined else {
        throw RPCError(RPCError.invalidInput, "cannot detect the language of the text")
    }
    return Locale.Language(identifier: language.rawValue)
}

func translationError(_ error: any Error) -> RPCError {
    switch error {
    case TranslationError.unsupportedSourceLanguage:
        RPCError(RPCError.invalidInput, "unsupported source language")
    case TranslationError.unsupportedTargetLanguage:
        RPCError(RPCError.invalidInput, "unsupported target language")
    case TranslationError.unsupportedLanguagePairing:
        RPCError(RPCError.invalidInput, "unsupported language pair")
    case TranslationError.unableToIdentifyLanguage:
        RPCError(RPCError.invalidInput, "cannot detect the language of the text")
    case TranslationError.nothingToTranslate:
        RPCError(RPCError.invalidInput, "nothing to translate")
    case TranslationError.notInstalled:
        RPCError(RPCError.unavailable, "the languages are not installed")
    default:
        RPCError(native: error)
    }
}

func availability(_ strategy: String) throws -> LanguageAvailability {
    switch strategy {
    case "highFidelity":
        if #available(macOS 26.4, *) {
            return LanguageAvailability(preferredStrategy: .highFidelity)
        }
        return LanguageAvailability()
    case "lowLatency":
        if #available(macOS 26.4, *) {
            return LanguageAvailability(preferredStrategy: .lowLatency)
        }
        throw RPCError(RPCError.unavailable, "the low latency strategy needs macOS 26.4")
    default:
        throw RPCError(RPCError.invalidParams, "unknown strategy \(strategy)")
    }
}

func session(
    from source: Locale.Language, to target: Locale.Language, strategy: String
) throws -> TranslationSession {
    switch strategy {
    case "highFidelity":
        if #available(macOS 26.4, *) {
            return TranslationSession(
                installedSource: source, target: target, preferredStrategy: .highFidelity)
        }
        return TranslationSession(installedSource: source, target: target)
    case "lowLatency":
        if #available(macOS 26.4, *) {
            return TranslationSession(
                installedSource: source, target: target, preferredStrategy: .lowLatency)
        }
        throw RPCError(RPCError.unavailable, "the low latency strategy needs macOS 26.4")
    default:
        throw RPCError(RPCError.invalidParams, "unknown strategy \(strategy)")
    }
}

let translate: Handler = { line in
    let params = try decodeParams(TranslateParams.self, from: line)
    let target = Locale.Language(identifier: params.target)
    var sources: [Locale.Language] = []
    if let source = params.source, !source.isEmpty {
        sources = Array(repeating: Locale.Language(identifier: source), count: params.texts.count)
    } else {
        sources = try params.texts.map(detectLanguage)
    }

    var groups: [String: [Int]] = [:]
    var results = [TranslatedText?](repeating: nil, count: params.texts.count)
    for (i, source) in sources.enumerated() {
        if params.source?.isEmpty ?? true, sameLanguage(source, target) {
            results[i] = TranslatedText(
                text: params.texts[i], source: source.minimalIdentifier,
                target: target.minimalIdentifier)
        } else {
            groups[source.minimalIdentifier, default: []].append(i)
        }
    }

    for (identifier, indexes) in groups.sorted(by: { $0.key < $1.key }) {
        try Task.checkCancellation()
        let source = Locale.Language(identifier: identifier)
        let session = try session(from: source, to: target, strategy: params.strategy)
        let requests = indexes.map {
            TranslationSession.Request(sourceText: params.texts[$0], clientIdentifier: String($0))
        }
        let responses: [TranslationSession.Response]
        do {
            responses = try await session.translations(from: requests)
        } catch {
            throw translationError(error)
        }
        for response in responses {
            guard let id = response.clientIdentifier, let i = Int(id) else { continue }
            results[i] = TranslatedText(
                text: response.targetText, source: response.sourceLanguage.minimalIdentifier,
                target: response.targetLanguage.minimalIdentifier)
        }
    }

    var translations: [TranslatedText] = []
    for result in results {
        guard let result else {
            throw RPCError(RPCError.frameworkError, "Translation returned too few results")
        }
        translations.append(result)
    }
    return TranslateResult(translations: translations)
}

let translationStatus: Handler = { line in
    let params = try decodeParams(StatusParams.self, from: line)
    let status = try await availability(params.strategy).status(
        from: Locale.Language(identifier: params.source),
        to: Locale.Language(identifier: params.target))
    let name =
        switch status {
        case .installed: "installed"
        case .supported: "supported"
        default: "unsupported"
        }
    return StatusResult(status: name)
}

let translationLanguages: Handler = { line in
    let params = try decodeParams(LanguagesParams.self, from: line)
    let languages = try await availability(params.strategy).supportedLanguages
    return LanguagesResult(languages: languages.map(\.minimalIdentifier).sorted())
}
