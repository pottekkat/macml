import Foundation
import NaturalLanguage

struct DetectParams: Decodable {
    let text: String
    let max: Int
}

struct LanguageHypothesis: Encodable {
    let language: String
    let confidence: Double
}

struct DetectResult: Encodable {
    let languages: [LanguageHypothesis]
}

struct EntitiesParams: Decodable {
    let text: String
    let language: String?
}

struct Span: Encodable {
    let text: String
    let start: Int
    let end: Int
    var kind: String?
}

struct SpansResult: Encodable {
    let spans: [Span]
}

struct TokenizeParams: Decodable {
    let text: String
    let unit: String
}

func span(_ text: String, _ range: Range<String.Index>, kind: String? = nil) -> Span {
    Span(
        text: String(text[range]),
        start: text.utf8.distance(from: text.startIndex, to: range.lowerBound),
        end: text.utf8.distance(from: text.startIndex, to: range.upperBound),
        kind: kind)
}

func trimmedRange(_ text: String, _ range: Range<String.Index>) -> Range<String.Index> {
    var lower = range.lowerBound
    var upper = range.upperBound
    while lower < upper, text[lower].isWhitespace {
        lower = text.index(after: lower)
    }
    while upper > lower, text[text.index(before: upper)].isWhitespace {
        upper = text.index(before: upper)
    }
    return lower..<upper
}

// Languages with a named entity model. Requesting the model for any other
// language hangs until the request times out after five minutes.
let entityLanguages: Set<NLLanguage> = [
    .english, .french, .german, .italian, .portuguese, .russian, .spanish, .turkish,
]

func requireEntityModel(_ language: NLLanguage) async throws {
    if NLTagger.availableTagSchemes(for: .word, language: language).contains(.nameType) {
        return
    }
    guard entityLanguages.contains(language) else {
        throw RPCError(
            RPCError.unavailable, "named entities are not available for \(language.rawValue)")
    }
    let assets: NLTagger.AssetsResult
    do {
        assets = try await NLTagger.requestAssets(for: language, tagScheme: .nameType)
    } catch {
        throw RPCError(native: error)
    }
    guard assets == .available else {
        throw RPCError(
            RPCError.unavailable, "named entities are not available for \(language.rawValue)")
    }
}

let detectLanguages: Handler = { line in
    let params = try decodeParams(DetectParams.self, from: line)
    let recognizer = NLLanguageRecognizer()
    recognizer.processString(params.text)
    let languages = recognizer.languageHypotheses(withMaximum: params.max)
        .filter { $0.key != .undetermined }
        .sorted { $0.value > $1.value }
        .map { LanguageHypothesis(language: $0.key.rawValue, confidence: $0.value) }
    return DetectResult(languages: languages)
}

let entities: Handler = { line in
    let params = try decodeParams(EntitiesParams.self, from: line)
    let text = params.text
    let locale: Locale.Language
    if let identifier = params.language, !identifier.isEmpty {
        locale = Locale.Language(identifier: identifier)
    } else {
        locale = try detectLanguage(text)
    }
    let language = NLLanguage(locale.languageCode?.identifier ?? locale.minimalIdentifier)
    try await requireEntityModel(language)
    try Task.checkCancellation()

    let tagger = NLTagger(tagSchemes: [.nameType])
    tagger.string = text
    tagger.setLanguage(language, range: text.startIndex..<text.endIndex)
    var spans: [Span] = []
    tagger.enumerateTags(
        in: text.startIndex..<text.endIndex, unit: .word, scheme: .nameType,
        options: [.omitWhitespace, .omitPunctuation, .joinNames]
    ) { tag, range in
        let kind: String? =
            switch tag {
            case .personalName: "person"
            case .placeName: "place"
            case .organizationName: "organization"
            default: nil
            }
        if let kind {
            spans.append(span(text, range, kind: kind))
        }
        return true
    }
    return SpansResult(spans: spans)
}

let tokenize: Handler = { line in
    let params = try decodeParams(TokenizeParams.self, from: line)
    let unit: NLTokenUnit =
        switch params.unit {
        case "word": .word
        case "sentence": .sentence
        case "paragraph": .paragraph
        default: throw RPCError(RPCError.invalidParams, "unknown unit \(params.unit)")
        }
    let text = params.text
    let tokenizer = NLTokenizer(unit: unit)
    tokenizer.string = text
    let spans = tokenizer.tokens(for: text.startIndex..<text.endIndex)
        .map { trimmedRange(text, $0) }
        .filter { !$0.isEmpty }
        .map { span(text, $0) }
    return SpansResult(spans: spans)
}
