package analyzer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"traupoly/internal/models"

	"github.com/sashabaranov/go-openai"
)

type ChatAnalyzer struct {
	client *openai.Client
	rules  models.MarketRules
}

func NewChatAnalyzer(apiKey string) *ChatAnalyzer {
	return &ChatAnalyzer{
		client: openai.NewClient(apiKey),
	}
}

func (a *ChatAnalyzer) SetRules(r models.MarketRules) {
	a.rules = r
}

func (a *ChatAnalyzer) GenerateRules(ctx context.Context, marketText string) (models.MarketRules, error) {
	prompt := fmt.Sprintf(`
You are a Betting Rules Extractor.
I will give you a list of markets for an event.

INPUT TEXT:
"""
%s
"""

YOUR TASK:
1. Identify the Target Speaker.
2. Extract Keywords and MinCount.

IMPORTANT RULES FOR COUNTING:
- Look strictly at the "Question" or "Target Word" text.
- ONLY set "min_count" > 1 if the text explicitly says "X+ times", "at least X", or similar (e.g., "Trump 3+ times").
- If the text is just a word (e.g., "Healthcare", "Venezuela", "Crypto"), the "min_count" MUST be 1.
- Do not guess numbers. Default is 1.

OUTPUT JSON ONLY:
{
  "target_speaker": "Name",
  "rules": [
    {"keyword": "trump", "min_count": 3},
    {"keyword": "healthcare", "min_count": 1}
  ]
}
`, marketText)

	resp, err := a.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: openai.GPT4oMini,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleSystem, Content: "You are a JSON config generator. Output only valid JSON."},
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature: 0.0,
	})

	if err != nil {
		return models.MarketRules{}, err
	}

	cleanJSON := strings.TrimPrefix(strings.TrimSuffix(resp.Choices[0].Message.Content, "```"), "```json")

	var aiResp models.AIConfigResponse
	if err := json.Unmarshal([]byte(cleanJSON), &aiResp); err != nil {
		return models.MarketRules{}, err
	}

	rules := models.MarketRules{
		TargetSpeaker: aiResp.TargetSpeaker,
		KeywordLimits: make(map[string]int),
	}

	for _, r := range aiResp.Rules {
		rules.KeywordLimits[strings.ToLower(r.Keyword)] = r.MinCount
	}

	return rules, nil
}

func (a *ChatAnalyzer) AnalyzeBatch(ctx context.Context, text string) (*models.Verdict, error) {
	keys := make([]string, 0)
	for k := range a.rules.KeywordLimits {
		keys = append(keys, k)
	}

	prompt := fmt.Sprintf(`
EVENT: %s
SPEAKER: %s
KEYWORDS TO COUNT: %v

TRANSCRIPT CHUNK:
"%s"

TASK:
1. Did the SPEAKER say any of the KEYWORDS?
2. Count how many times each keyword was said EXPLICITLY in this chunk.
3. Ignore negations ("I will NOT say X").

OUTPUT JSON:
{
  "matches": {"Keyword1": 1, "Keyword2": 0},
  "speaker_name": "detected name",
  "reason": "context",
  "quote": "relevant phrase"
}
`, a.rules.Title, a.rules.TargetSpeaker, keys, text)

	resp, err := a.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: openai.GPT4oMini,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleSystem, Content: "Output JSON only."},
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature: 0.0,
	})

	if err != nil {
		return nil, err
	}

	clean := strings.TrimPrefix(strings.TrimSuffix(resp.Choices[0].Message.Content, "```"), "```json")
	var v models.Verdict
	if err := json.Unmarshal([]byte(clean), &v); err != nil {
		return nil, err
	}
	return &v, nil
}
