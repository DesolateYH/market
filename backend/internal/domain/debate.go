package domain

// AnalysisMode is how a report was produced.
type AnalysisMode string

const (
	// AnalysisModeStandard is one call: evidence in, report out.
	AnalysisModeStandard AnalysisMode = "standard"
	// AnalysisModeDebate is three: a bull case, a bear rebuttal, then a judge.
	//
	// It costs three times the tokens and three times the wall clock, so it is
	// opt-in per run rather than a setting. Whether it is worth that is not a
	// matter of opinion here — debate verdicts land in the same table as standard
	// ones, so the scorecard can be sliced by mode and answer it with data.
	AnalysisModeDebate AnalysisMode = "debate"
)

func (m AnalysisMode) Valid() bool {
	switch m {
	case AnalysisModeStandard, AnalysisModeDebate:
		return true
	}
	return false
}

func (m AnalysisMode) Normalized() AnalysisMode {
	if m == "" {
		return AnalysisModeStandard
	}
	return m
}

// DebateRound names one side of the argument.
type DebateRound string

const (
	DebateRoundBull  DebateRound = "bull"
	DebateRoundBear  DebateRound = "bear"
	DebateRoundJudge DebateRound = "judge"
)

var debateRoundLabels = map[DebateRound]string{
	DebateRoundBull:  "看多论证",
	DebateRoundBear:  "看空反驳",
	DebateRoundJudge: "裁决",
}

func (r DebateRound) Label() string {
	if label, ok := debateRoundLabels[r]; ok {
		return label
	}
	return string(r)
}

// DebateTranscript is what the two sides argued, kept alongside the report the
// judge wrote from them.
//
// Both sides are stored rather than summarized away: the value of the debate is
// that the bear case is visible even when the judge sided with the bull. A
// report that quietly absorbed the counter-argument is the single-voice report
// this exists to replace.
type DebateTranscript struct {
	Bull string `json:"bull"`
	Bear string `json:"bear"`
}

// HasContent reports whether there is an argument worth showing.
func (t DebateTranscript) HasContent() bool {
	return t.Bull != "" || t.Bear != ""
}
