package domain

import "testing"

func TestNormalizeSentiment(t *testing.T) {
	cases := map[string]DigestSentiment{
		"positive": SentimentPositive,
		"利好":       SentimentPositive,
		"negative": SentimentNegative,
		"利空":       SentimentNegative,
		"neutral":  SentimentNeutral,
		"":         SentimentNeutral,
		"garbage":  SentimentNeutral,
	}
	for in, want := range cases {
		if got := NormalizeSentiment(in); got != want {
			t.Errorf("NormalizeSentiment(%q) = %q, want %q", in, got, want)
		}
	}
}
