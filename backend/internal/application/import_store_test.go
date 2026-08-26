package application

import (
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func testImage(size int) ImportImage {
	return ImportImage{Filename: "s.png", ContentType: "image/png", Bytes: make([]byte, size)}
}

/*
A long screenshot arrives as several chunks, and every one of them has to come
back out.

The client cuts a tall capture into pieces before uploading — one full-size
canvas is 250MB of WebView memory it does not have — so an import is a list of
images, in top-to-bottom order, not one image. The read side is `Images()` alone
for exactly this reason: an `Image()` that answered with the first chunk would
compile everywhere and silently import a fifth of someone's holdings.
*/
func TestImportStoreKeepsEveryChunkInOrder(t *testing.T) {
	store := NewImportStore()
	first := ImportImage{Filename: "chunk-1.jpg", ContentType: "image/jpeg", Bytes: []byte{1}}
	second := ImportImage{Filename: "chunk-2.jpg", ContentType: "image/jpeg", Bytes: []byte{2, 2}}
	id := store.Put("u1", first, second)

	got, err := store.Images("u1", id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected both chunks, got %d", len(got))
	}
	if got[0].Filename != "chunk-1.jpg" || got[1].Filename != "chunk-2.jpg" {
		t.Fatalf("chunks came back out of order: %q then %q", got[0].Filename, got[1].Filename)
	}
}

// The byte cap is what stops a full registry of pending imports from holding a
// gigabyte of screenshots, so it has to count all of them, not the first.
func TestImportStoreCountsEveryChunkAgainstTheByteCap(t *testing.T) {
	store := NewImportStore()
	store.Put("u1", testImage(10), testImage(20), testImage(30))
	if got := store.bytes(); got != 60 {
		t.Fatalf("expected all three chunks counted, got %d bytes", got)
	}
}

// And releasing the images once the preview exists has to release all of them.
func TestImportStoreReleasesEveryChunkOnceThePreviewIsSaved(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(10), testImage(20))
	if err := store.SavePreview(id, domain.PortfolioImportPreview{}); err != nil {
		t.Fatal(err)
	}
	if got := store.bytes(); got != 0 {
		t.Fatalf("expected every chunk released, got %d bytes", got)
	}
}

func TestImportStoreHandsTheImageBackToItsOwner(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(10))

	got, err := store.Images("u1", id)
	if err != nil {
		t.Fatalf("owner must be able to read the image back: %v", err)
	}
	if len(got) != 1 || len(got[0].Bytes) != 10 {
		t.Fatalf("expected the stored image, got %+v", got)
	}
}

// One error for "missing" and "someone else's", so a second account cannot probe
// for import ids that are not theirs.
func TestImportStoreHidesOtherAccountsImports(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(10))

	if _, err := store.Images("u2", id); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected ErrImportNotFound for another account, got %v", err)
	}
	if _, err := store.Preview("u2", id); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected ErrImportNotFound for another account, got %v", err)
	}
}

func TestImportStoreReturnsTheSavedPreview(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(10))

	if err := store.SavePreview(id, domain.PortfolioImportPreview{ID: id, Engine: domain.ImportEngineVision}); err != nil {
		t.Fatalf("save preview: %v", err)
	}
	preview, err := store.Preview("u1", id)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.Engine != domain.ImportEngineVision {
		t.Fatalf("expected the saved preview, got %+v", preview)
	}
}

// Asking for a preview before recognition has finished is not the same as asking
// for one that never existed: the page has to keep waiting, not show "gone".
func TestImportStoreSeparatesNotReadyFromNotFound(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(10))

	if _, err := store.Preview("u1", id); !errors.Is(err, ErrImportNotReady) {
		t.Fatalf("expected ErrImportNotReady before the preview is saved, got %v", err)
	}
}

// The screenshot is the big part of an entry (up to 8MB) and is only needed until
// it has been read. Holding it after that is how 200 imports become 1.6GB.
func TestImportStoreDropsTheImageOnceThePreviewIsSaved(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(1000))

	_ = store.SavePreview(id, domain.PortfolioImportPreview{ID: id})

	if store.bytes() != 0 {
		t.Fatalf("expected the image bytes released, still holding %d", store.bytes())
	}
	if _, err := store.Images("u1", id); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected the image gone after the preview was saved, got %v", err)
	}
}

// A failed recognition keeps its image: retry re-runs the original task, and
// re-running it without the picture would fail for a second, unrelated reason.
func TestImportStoreKeepsTheImageForARetry(t *testing.T) {
	store := NewImportStore()
	id := store.Put("u1", testImage(1000))

	if _, err := store.Images("u1", id); err != nil {
		t.Fatalf("expected the image still available for a retry: %v", err)
	}
}

func TestImportStoreExpiresOldEntries(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	store := NewImportStore()
	store.now = func() time.Time { return now }
	id := store.Put("u1", testImage(10))
	_ = store.SavePreview(id, domain.PortfolioImportPreview{ID: id})

	now = now.Add(importStoreTTL + time.Second)
	if _, err := store.Preview("u1", id); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected an expired entry to be gone, got %v", err)
	}
}

func TestImportStoreEvictsTheOldestWhenFull(t *testing.T) {
	store := NewImportStore()
	store.maxEntries = 2

	first := store.Put("u1", testImage(10))
	second := store.Put("u1", testImage(10))
	third := store.Put("u1", testImage(10))

	if _, err := store.Images("u1", first); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected the oldest entry evicted, got %v", err)
	}
	for _, id := range []string{second, third} {
		if _, err := store.Images("u1", id); err != nil {
			t.Fatalf("expected %s kept, got %v", id, err)
		}
	}
}

// The byte cap matters more than the count: eight 8MB screenshots are 64MB even
// though they are nowhere near maxEntries.
func TestImportStoreEvictsOnTotalBytes(t *testing.T) {
	store := NewImportStore()
	store.maxBytes = 100

	first := store.Put("u1", testImage(60))
	second := store.Put("u1", testImage(60))

	if _, err := store.Images("u1", first); !errors.Is(err, ErrImportNotFound) {
		t.Fatalf("expected the oldest evicted once over the byte cap, got %v", err)
	}
	if _, err := store.Images("u1", second); err != nil {
		t.Fatalf("expected the newest kept, got %v", err)
	}
}

// Whatever the caps, the entry that was just accepted has to survive its own
// Put — evicting it would fail the task that is about to look it up.
func TestImportStoreNeverEvictsTheEntryItJustAccepted(t *testing.T) {
	store := NewImportStore()
	store.maxEntries = 1
	store.maxBytes = 1

	id := store.Put("u1", testImage(5000))

	if _, err := store.Images("u1", id); err != nil {
		t.Fatalf("expected the new entry to survive its own Put, got %v", err)
	}
}
