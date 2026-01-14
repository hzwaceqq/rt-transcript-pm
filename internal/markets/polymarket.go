package markets

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type EventResponse struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Markets     []Market `json:"markets"`
}

type Market struct {
	Question       string `json:"question"`
	GroupItemTitle string `json:"groupItemTitle"`
}

func GetMarketDetails(url string) (string, string, error) {
	parts := strings.Split(url, "/event/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("invalid polymarket link format")
	}

	slug := parts[1]
	if idx := strings.IndexAny(slug, "/?"); idx != -1 {
		slug = slug[:idx]
	}

	apiURL := fmt.Sprintf("https://gamma-api.polymarket.com/events?slug=%s", slug)
	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(apiURL)
	if err != nil {
		return "", "", fmt.Errorf("api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("api returned status: %d", resp.StatusCode)
	}

	var events []EventResponse
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		return "", "", fmt.Errorf("json decode failed: %w", err)
	}

	if len(events) == 0 {
		return "", "", fmt.Errorf("event not found by slug: %s", slug)
	}

	event := events[0]

	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("EVENT TITLE: %s\n", event.Title))
	sb.WriteString(fmt.Sprintf("GENERAL RULES: %s\n\n", event.Description))
	sb.WriteString("SPECIFIC BETTING MARKETS (TARGETS):\n")

	for _, m := range event.Markets {
		sb.WriteString(fmt.Sprintf("- Question: %s\n", m.Question))
		if m.GroupItemTitle != "" {
			sb.WriteString(fmt.Sprintf("  Target Word: \"%s\"\n", m.GroupItemTitle))
		}
		sb.WriteString("\n")
	}

	return event.Title, sb.String(), nil
}
