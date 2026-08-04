package domain

// AnalysisStage identifies a step of the portfolio analysis pipeline.
type AnalysisStage string

const (
	StageQuotes  AnalysisStage = "quotes"
	StageSources AnalysisStage = "sources"
	StageAI      AnalysisStage = "ai"
	// Screenshot import: reading the picture, then looking the names up.
	StageRecognize AnalysisStage = "recognize"
	StageMatch     AnalysisStage = "match"
)

// AnalysisProgress is a progress event emitted while an analysis is running.
type AnalysisProgress struct {
	Stage   AnalysisStage `json:"stage"`
	Message string        `json:"message"`
	Current int           `json:"current,omitempty"`
	Total   int           `json:"total,omitempty"`
}
