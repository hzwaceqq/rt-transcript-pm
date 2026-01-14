package models

type BotState int

const (
	StateIdle BotState = iota
	StateWaitingStream
	StateMonitoring
)

type MarketRules struct {
	Title         string
	Description   string
	TargetSpeaker string
	KeywordLimits map[string]int
}

type Verdict struct {
	Matches     map[string]int
	SpeakerName string
	Reason      string
	Quote       string
}

type AIConfigResponse struct {
	TargetSpeaker string `json:"target_speaker"`
	Rules         []struct {
		Keyword  string `json:"keyword"`
		MinCount int    `json:"min_count"`
	} `json:"rules"`
}
