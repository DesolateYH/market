package ai

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// A fake claude-agent-acp that records the prompt request and answers it.
// `caps` is spliced into the initialize result so a test can say whether this
// agent claims to read pictures.
func fakeImageAgent(t *testing.T, caps string) string {
	t.Helper()
	dir := t.TempDir()
	promptFile := filepath.Join(dir, "prompt.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false` + caps + `}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
echo "$line" > ` + promptFile + `
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"[]"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(filepath.Join(dir, "claude-agent-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return promptFile
}

func acpImageConfig() domain.AIConfig {
	return domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentClaudeCode,
			TimeoutSeconds: 5,
			Model:          "default",
		},
	}
}

/*
The order of the three blocks is the test's whole point.

GenerateText concatenates system and user into one text block, and copying that
here would put the instructions and the question on the same side of the image.
For a single-image extraction the instructions have to frame the picture and the
question has to follow it — that ordering is what the two existing prompts were
written against, and it is what the model reads best.
*/
func TestACPGenerateFromImageSendsInstructionsThenImageThenQuestion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	promptFile := fakeImageAgent(t, `,"promptCapabilities":{"image":true}`)

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	report, err := analyzer.GenerateFromImage(ctx, "SYSTEM-PROMPT", "USER-PROMPT", application.ImportImage{
		Filename:    "slice-1.jpg",
		ContentType: "image/jpeg",
		Bytes:       []byte{0xff, 0xd8, 0xff, 0xe0},
	}, acpImageConfig())
	if err != nil {
		t.Fatalf("GenerateFromImage: %v", err)
	}
	if report != "[]" {
		t.Fatalf("unexpected report: %q", report)
	}

	raw, err := os.ReadFile(promptFile)
	if err != nil {
		t.Fatalf("session/prompt not sent: %v", err)
	}
	sent := string(raw)
	sys := strings.Index(sent, "SYSTEM-PROMPT")
	img := strings.Index(sent, base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff, 0xe0}))
	user := strings.Index(sent, "USER-PROMPT")
	if sys < 0 || img < 0 || user < 0 {
		t.Fatalf("prompt is missing a block: sys=%d img=%d user=%d\n%s", sys, img, user, sent)
	}
	if !(sys < img && img < user) {
		t.Fatalf("blocks out of order: sys=%d img=%d user=%d\n%s", sys, img, user, sent)
	}
	// The agent forwards mimeType straight into Anthropic's media_type, so a
	// wrong one here is a rejected request upstream, not a local detail.
	if !strings.Contains(sent, `"mimeType":"image/jpeg"`) {
		t.Fatalf("image block lost its mime type: %s", sent)
	}
}

/*
An agent that does not claim the image capability must fail loudly.

Silence is what this whole change is undoing: the importer used to answer "this
provider cannot read pictures" by quietly running OCR instead and presenting the
result as a success. A typed error is what lets the caller say the true sentence.
*/
func TestACPGenerateFromImageRefusesAnAgentWithoutTheImageCapability(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	promptFile := fakeImageAgent(t, "")

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := analyzer.GenerateFromImage(ctx, "sys", "user", application.ImportImage{
		ContentType: "image/jpeg",
		Bytes:       []byte{1, 2, 3},
	}, acpImageConfig())
	if !errors.Is(err, domain.ErrAIImageUnsupported) {
		t.Fatalf("want ErrAIImageUnsupported, got %v", err)
	}
	// And it must not have spent a prompt finding out.
	if _, statErr := os.Stat(promptFile); statErr == nil {
		t.Fatal("a prompt was sent to an agent that cannot read images")
	}
}

// An empty image is a caller bug, not something to spend an agent launch on.
func TestACPGenerateFromImageRejectsAnEmptyImage(t *testing.T) {
	analyzer := NewACPAnalyzer()
	_, err := analyzer.GenerateFromImage(context.Background(), "sys", "user", application.ImportImage{
		ContentType: "image/jpeg",
	}, acpImageConfig())
	if err == nil {
		t.Fatal("want an error for an empty image")
	}
}
