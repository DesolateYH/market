package ai

import "strings"

// extractJSONPayload pulls a JSON object/array out of an LLM response. Models
// often ignore "don't use code blocks" and wrap the JSON in a ```json fence or
// add a prose preamble/postamble; this strips a leading/trailing fence and then
// slices to the outermost {...} or [...] so json.Unmarshal sees clean JSON.
func extractJSONPayload(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = s[:idx]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexAny(s, "{[")
	end := strings.LastIndexAny(s, "}]")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
