package bridge

// PrivacyNormRect is a Vision normalized bounding box (origin bottom-left).
type PrivacyNormRect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// PrivacyLine is one OCR text line accompanied by per-Unicode-scalar boxes.
type PrivacyLine struct {
	Text       string            `json:"text"`
	X          float64           `json:"x"`
	Y          float64           `json:"y"`
	W          float64           `json:"w"`
	H          float64           `json:"h"`
	Confidence float64           `json:"confidence"`
	CharBoxes  []PrivacyNormRect `json:"charBoxes"`
}

// PrivacyVisualHit describes a detected visual privacy region (barcode, face).
type PrivacyVisualHit struct {
	Kind       string  `json:"kind"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
	Confidence float64 `json:"confidence"`
	Text       string  `json:"text,omitempty"`
}

// PrivacySpanHit describes a sensitive rune span inside one PrivacyLine.
type PrivacySpanHit struct {
	LineIdx    int     `json:"lineIdx"`
	StartRune  int     `json:"startRune"`
	EndRune    int     `json:"endRune"`
	Category   string  `json:"category"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

// PrivacyScanResult is the Pass 1 output from KairoNative.
type PrivacyScanResult struct {
	Lines             []PrivacyLine      `json:"lines"`
	VisualHits        []PrivacyVisualHit `json:"visualHits"`
	SpanHits          []PrivacySpanHit   `json:"spanHits"`
	SemanticAvailable bool               `json:"semanticAvailable"`
	ElapsedMs         int                `json:"elapsedMs"`
}

// PrivacySemanticLineInput is one OCR line sent to Pass 2 local semantic NER.
type PrivacySemanticLineInput struct {
	LineIdx int    `json:"lineIdx"`
	Text    string `json:"text"`
}

// PrivacySemanticResult is the Pass 2 output from macOS FoundationModels.
type PrivacySemanticResult struct {
	SpanHits  []PrivacySpanHit `json:"spanHits"`
	Available bool             `json:"available"`
	ElapsedMs int              `json:"elapsedMs"`
}
