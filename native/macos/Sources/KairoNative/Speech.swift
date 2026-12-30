import AVFoundation
import Foundation

private var speechSynthesizer: AVSpeechSynthesizer?

/// Speaks text with the offline system speech synthesizer. Must run on the main
/// thread; never logs the spoken text.
func ttsSpeak(_ text: String, language: String, speed: Float = 1.0) -> Int32 {
    let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else { return -1 }
    return onMain {
        if speechSynthesizer == nil {
            speechSynthesizer = AVSpeechSynthesizer()
        }
        guard let synth = speechSynthesizer else { return -1 }
        if synth.isSpeaking {
            synth.stopSpeaking(at: .immediate)
        }
        let utterance = AVSpeechUtterance(string: text)
        let tag = language.trimmingCharacters(in: .whitespacesAndNewlines)
        if !tag.isEmpty, let voice = AVSpeechSynthesisVoice(language: tag) {
            utterance.voice = voice
        }
        let clamped = max(0.5, min(2.0, speed))
        if abs(clamped - 1.0) > 0.01 {
            let def = AVSpeechUtteranceDefaultSpeechRate
            if clamped < 1.0 {
                let t = (clamped - 0.5) / 0.5
                utterance.rate = 0.35 + t * (def - 0.35)
            } else {
                let t = (clamped - 1.0) / 1.0
                utterance.rate = def + t * (0.72 - def)
            }
        }
        synth.speak(utterance)
        return 0
    }
}

@_cdecl("kairo_tts_speaking")
public func kairo_tts_speaking() -> Int32 {
    onMain { speechSynthesizer?.isSpeaking == true ? 1 : 0 }
}

/// Immediately stops any active system speech synthesis.
func ttsStop() -> Int32 {
    return onMain {
        guard let synth = speechSynthesizer else { return 0 }
        if synth.isSpeaking {
            synth.stopSpeaking(at: .immediate)
        }
        return 0
    }
}
