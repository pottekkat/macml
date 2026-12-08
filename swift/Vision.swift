import Foundation
import ImageIO
import Vision

struct ImageSource: Decodable {
    let path: String?
    let data: Data?

    func load() throws -> (CGImageSource, ImageRequestHandlerInput) {
        let source: CGImageSource?
        let input: ImageRequestHandlerInput
        if let path {
            let url = URL(fileURLWithPath: path)
            guard FileManager.default.isReadableFile(atPath: path) else {
                throw RPCError(RPCError.invalidInput, "cannot read \(path)")
            }
            source = CGImageSourceCreateWithURL(url as CFURL, nil)
            input = .url(url)
        } else if let data {
            source = CGImageSourceCreateWithData(data as CFData, nil)
            input = .data(data)
        } else {
            throw RPCError(RPCError.invalidParams, "path or data is required")
        }
        guard let source, CGImageSourceGetCount(source) > 0 else {
            throw RPCError(RPCError.invalidInput, "unsupported or corrupt image")
        }
        return (source, input)
    }
}

enum ImageRequestHandlerInput {
    case url(URL)
    case data(Data)
}

struct Size {
    let width: Int
    let height: Int

    init(_ source: CGImageSource) throws {
        guard
            let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
            let w = props[kCGImagePropertyPixelWidth] as? Int,
            let h = props[kCGImagePropertyPixelHeight] as? Int
        else {
            throw RPCError(RPCError.invalidInput, "unsupported or corrupt image")
        }
        let orientation = props[kCGImagePropertyOrientation] as? UInt32 ?? 1
        if (5...8).contains(orientation) {
            (width, height) = (h, w)
        } else {
            (width, height) = (w, h)
        }
    }
}

struct RecognizeTextParams: Decodable {
    let image: ImageSource
    let languages: [String]?
    let level: String
    let languageCorrection: Bool
    let customWords: [String]?
    let minTextHeight: Float?
}

struct TextLine: Encodable {
    let text: String
    let confidence: Float
    let x: Int
    let y: Int
    let width: Int
    let height: Int
}

struct RecognizeTextResult: Encodable {
    let width: Int
    let height: Int
    let lines: [TextLine]
}

func recognitionLevel(_ name: String) throws -> RecognizeTextRequest.RecognitionLevel {
    switch name {
    case "accurate": .accurate
    case "fast": .fast
    default: throw RPCError(RPCError.invalidParams, "unknown recognition level \(name)")
    }
}

let recognizeText: Handler = { line in
    let params = try decodeParams(RecognizeTextParams.self, from: line)
    var request = RecognizeTextRequest()
    request.recognitionLevel = try recognitionLevel(params.level)
    request.usesLanguageCorrection = params.languageCorrection
    request.customWords = params.customWords ?? []
    if let minTextHeight = params.minTextHeight, minTextHeight > 0 {
        request.minimumTextHeightFraction = minTextHeight
    }
    let languages = params.languages ?? []
    if languages.isEmpty {
        request.automaticallyDetectsLanguage = true
    } else {
        let supported = request.supportedRecognitionLanguages
        request.recognitionLanguages = try languages.map { identifier in
            let language = Locale.Language(identifier: identifier)
            guard
                let match = supported.first(where: {
                    $0.languageCode == language.languageCode && $0.script == language.script
                })
            else {
                throw RPCError(RPCError.invalidInput, "unsupported language \(identifier)")
            }
            return match
        }
    }

    let (source, input) = try params.image.load()
    let size = try Size(source)
    let observations: [RecognizedTextObservation]
    switch input {
    case .url(let url): observations = try await request.perform(on: url)
    case .data(let data): observations = try await request.perform(on: data)
    }

    let w = Double(size.width)
    let h = Double(size.height)
    let lines = observations.compactMap { observation -> TextLine? in
        guard let candidate = observation.topCandidates(1).first else { return nil }
        let box = observation.boundingBox.cgRect
        let minX = max(0, Int((box.minX * w).rounded(.down)))
        let minY = max(0, Int(((1 - box.maxY) * h).rounded(.down)))
        let maxX = min(size.width, Int((box.maxX * w).rounded(.up)))
        let maxY = min(size.height, Int(((1 - box.minY) * h).rounded(.up)))
        return TextLine(
            text: candidate.string,
            confidence: candidate.confidence,
            x: minX,
            y: minY,
            width: max(0, maxX - minX),
            height: max(0, maxY - minY)
        )
    }
    return RecognizeTextResult(width: size.width, height: size.height, lines: lines)
}

struct TextLanguagesParams: Decodable {
    let level: String
}

struct TextLanguagesResult: Encodable {
    let languages: [String]
}

let textLanguages: Handler = { line in
    let params = try decodeParams(TextLanguagesParams.self, from: line)
    var request = RecognizeTextRequest()
    request.recognitionLevel = try recognitionLevel(params.level)
    return TextLanguagesResult(
        languages: request.supportedRecognitionLanguages.map(\.minimalIdentifier))
}
