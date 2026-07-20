package ai

import "testing"

func TestExtractJSONPayload(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain object", `{"a":1}`, `{"a":1}`},
		{"plain array", `[1,2]`, `[1,2]`},
		{"leading/trailing whitespace", "  {\"a\":1}\n", `{"a":1}`},
		{"json code fence", "```json\n{\"a\":1}\n```", `{"a":1}`},
		{"bare code fence", "```\n[1,2]\n```", `[1,2]`},
		{"prose preamble", "好的，结果如下：\n{\"a\":1}", `{"a":1}`},
		{"fence with trailing prose", "```json\n{\"a\":1}\n```\n以上。", `{"a":1}`},
	}
	for _, c := range cases {
		if got := extractJSONPayload(c.in); got != c.want {
			t.Errorf("%s: extractJSONPayload(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}
