package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// A provider that accepts the connection and then says nothing is the shape
// that used to hang forever: go-openai's default config hands the client an
// &http.Client{} whose zero Timeout means no deadline at all, and the async
// analysis path runs on a context.Background() with only a cancel on it. Two
// of those and the task queue — two workers — is dead until someone notices
// and cancels by hand.
func TestOpenAIGenerateTextGivesUpOnAProviderThatNeverAnswers(t *testing.T) {
	restore := openAIRequestCeiling
	openAIRequestCeiling = 150 * time.Millisecond
	t.Cleanup(func() { openAIRequestCeiling = restore })

	blocked := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-blocked
	}))
	// Registered before the unblock so cleanup runs in the other order: Close
	// waits for the in-flight handler, which is waiting on this channel.
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(blocked) })

	done := make(chan error, 1)
	go func() {
		_, err := OpenAIAnalyzer{}.GenerateText(context.Background(), "s", "u", domain.AIConfig{
			BaseURL: server.URL, APIKey: "k", ModelName: "m",
		})
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a provider that never answers must not read as a successful generation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GenerateText never returned: the request has no ceiling of its own")
	}
}

// The vision path builds its own client the same way, and its callers bound it
// with a per-slice deadline — but only on the import path. The ceiling has to
// sit on the client so every entrance is covered.
func TestOpenAIGenerateFromImageGivesUpOnAProviderThatNeverAnswers(t *testing.T) {
	restore := openAIRequestCeiling
	openAIRequestCeiling = 150 * time.Millisecond
	t.Cleanup(func() { openAIRequestCeiling = restore })
	restoreBackoff := rateLimitBackoff
	rateLimitBackoff = time.Millisecond
	t.Cleanup(func() { rateLimitBackoff = restoreBackoff })

	blocked := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-blocked
	}))
	// Registered before the unblock so cleanup runs in the other order: Close
	// waits for the in-flight handler, which is waiting on this channel.
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(blocked) })

	done := make(chan error, 1)
	go func() {
		_, err := OpenAIAnalyzer{}.GenerateFromImage(context.Background(), "s", "u",
			application.ImportImage{Filename: "s.jpg", ContentType: "image/jpeg", Bytes: []byte{0xff, 0xd8}},
			domain.AIConfig{BaseURL: server.URL, APIKey: "k", ModelName: "m"})
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a provider that never answers must not read as a successful read of the image")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GenerateFromImage never returned: the request has no ceiling of its own")
	}
}
