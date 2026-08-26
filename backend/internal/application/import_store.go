package application

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// ErrImportNotFound means the import does not exist, has expired, or belongs to
// someone else. One error for all three so a second account cannot probe for
// import ids that are not theirs.
var ErrImportNotFound = errors.New("导入记录不存在或已过期")

// ErrImportNotReady means recognition has not finished yet. Distinct from
// ErrImportNotFound because the page reacts differently: keep waiting for the
// task, rather than tell the user the result is gone.
var ErrImportNotReady = errors.New("识别尚未完成")

const (
	// A screenshot import is a draft on its way into a form, so it only has to
	// outlive the recognition and the page refresh that follows it.
	importStoreTTL = time.Hour
	// Caps are on both count and size: entries are cheap once their image has
	// been released, but a pending one carries up to 8MB.
	importStoreMaxEntries = 32
	importStoreMaxBytes   = 64 << 20
)

type importEntry struct {
	userID string
	// One import is a list of images, in top-to-bottom order: the client cuts a
	// tall capture into chunks before uploading, because one full-size canvas is
	// 250MB of WebView memory it does not have. A single-image entry is just a
	// list of one.
	images    []ImportImage
	preview   *domain.PortfolioImportPreview
	createdAt time.Time
}

func (e *importEntry) bytes() int {
	total := 0
	for _, img := range e.images {
		total += len(img.Bytes)
	}
	return total
}

// ImportStore holds a screenshot while its recognition task runs, and the
// resulting preview afterwards.
//
// It exists because recognition moved off the request path: the upload answers
// with a task id, so the picture has to wait somewhere for the worker, and the
// preview has to wait somewhere for a page that may be reloaded before it is
// read. Both are in memory on purpose — the task registry they belong to is too
// (a restart loses its tasks either way), and an import preview is a draft, not
// a record: nothing refers to it once its rows are in the form.
//
// Everything is bounded. Without the caps below, a Spec-held 8MB image per task
// times the registry's 200 slots is 1.6GB of screenshots nobody will look at.
type ImportStore struct {
	mu      sync.Mutex
	entries map[string]*importEntry
	// Insertion order, so eviction can drop the oldest without sorting.
	order      []string
	totalBytes int

	maxEntries int
	maxBytes   int
	ttl        time.Duration
	now        func() time.Time
	newID      func() string
}

func NewImportStore() *ImportStore {
	return &ImportStore{
		entries:    make(map[string]*importEntry),
		maxEntries: importStoreMaxEntries,
		maxBytes:   importStoreMaxBytes,
		ttl:        importStoreTTL,
		now:        func() time.Time { return time.Now().UTC() },
		newID:      randomImportID,
	}
}

func randomImportID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Put accepts the chunks of one screenshot, in top-to-bottom order, and returns
// the id the task and the page will use.
//
// Variadic so a caller with a single image — the assistant's trade screenshot —
// reads the way it always did.
func (s *ImportStore) Put(userID string, images ...ImportImage) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.newID()
	s.purgeExpiredLocked()
	entry := &importEntry{userID: userID, images: append([]ImportImage(nil), images...), createdAt: s.now()}
	s.entries[id] = entry
	s.order = append(s.order, id)
	s.totalBytes += entry.bytes()
	// Keeping the new entry is the point of the call, so trim around it.
	s.trimLocked(id)
	return id
}

// Drop forgets an entry. Used when the upload is accepted but the task behind it
// is not, so a rejected import does not leave its screenshot resident for an hour.
func (s *ImportStore) Drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropLocked(id)
	for i, held := range s.order {
		if held == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
}

// Images returns every chunk of the screenshot, in order, for a caller who owns
// it. Once the preview has been saved they are gone, which is why the executor
// reads them first.
//
// There is deliberately no Image() beside this. A convenience that answered with
// the first chunk would compile at every call site and silently import a fifth
// of someone's holdings — the failure would look like a bad recognition, not
// like a missing loop.
func (s *ImportStore) Images(userID, id string) ([]ImportImage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.ownedLocked(userID, id)
	if entry == nil || entry.bytes() == 0 {
		return nil, ErrImportNotFound
	}
	return append([]ImportImage(nil), entry.images...), nil
}

// SavePreview stores the result and releases the screenshot: it has been read,
// and it is the only large thing an entry holds.
func (s *ImportStore) SavePreview(id string, preview domain.PortfolioImportPreview) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.entries[id]
	if entry == nil {
		return ErrImportNotFound
	}
	stored := preview
	entry.preview = &stored
	s.totalBytes -= entry.bytes()
	entry.images = nil
	return nil
}

// Preview returns a finished preview to its owner.
func (s *ImportStore) Preview(userID, id string) (domain.PortfolioImportPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.ownedLocked(userID, id)
	if entry == nil {
		return domain.PortfolioImportPreview{}, ErrImportNotFound
	}
	if entry.preview == nil {
		return domain.PortfolioImportPreview{}, ErrImportNotReady
	}
	return *entry.preview, nil
}

// ownedLocked resolves an id for one user, expiring it first. Callers hold s.mu.
func (s *ImportStore) ownedLocked(userID, id string) *importEntry {
	s.purgeExpiredLocked()
	entry := s.entries[id]
	if entry == nil || entry.userID != userID {
		return nil
	}
	return entry
}

func (s *ImportStore) purgeExpiredLocked() {
	if s.ttl <= 0 {
		return
	}
	cutoff := s.now().Add(-s.ttl)
	kept := s.order[:0]
	for _, id := range s.order {
		entry := s.entries[id]
		if entry == nil {
			continue
		}
		if entry.createdAt.Before(cutoff) {
			s.dropLocked(id)
			continue
		}
		kept = append(kept, id)
	}
	s.order = kept
}

// trimLocked drops the oldest entries until both caps hold again, never dropping
// keep (the entry the current call just accepted).
func (s *ImportStore) trimLocked(keep string) {
	for len(s.order) > 0 && (len(s.entries) > s.maxEntries || s.totalBytes > s.maxBytes) {
		oldest := s.order[0]
		if oldest == keep {
			return
		}
		s.order = s.order[1:]
		s.dropLocked(oldest)
	}
}

func (s *ImportStore) dropLocked(id string) {
	if entry := s.entries[id]; entry != nil {
		s.totalBytes -= entry.bytes()
		delete(s.entries, id)
	}
}

// bytes is a test helper: the byte cap is the reason the image is released, so a
// test has to be able to see it happen.
func (s *ImportStore) bytes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.totalBytes
}
