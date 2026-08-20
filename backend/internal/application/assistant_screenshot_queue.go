package application

import (
	"errors"

	"market-backend/internal/application/task"
)

// errImportUnavailable is what a build without image import says, in the same words
// the import endpoint uses.
var errImportUnavailable = errors.New("截图导入未启用")

// AssistantScreenshotQueue parks a picture and queues the recognition that
// already exists.
//
// An interface so the service can be tested without a task registry, and so it
// is visible in one line that the assistant's only relationship with image
// recognition is 「排既有的那个任务」.
type AssistantScreenshotQueue interface {
	QueueScreenshot(userID string, image ImportImage) (taskID string, importID string, err error)
}

// ScreenshotQueue is the real one: the same store the import form's uploads land
// in, and the same task type the import form enqueues.
//
// This is the first import of application/task from application itself. It is
// one-directional — task imports only domain — so there is no cycle.
type ScreenshotQueue struct {
	store *ImportStore
	tasks *task.Registry
}

func NewScreenshotQueue(store *ImportStore, tasks *task.Registry) ScreenshotQueue {
	return ScreenshotQueue{store: store, tasks: tasks}
}

func (q ScreenshotQueue) QueueScreenshot(userID string, image ImportImage) (string, string, error) {
	if q.store == nil || q.tasks == nil {
		return "", "", errImportUnavailable
	}
	importID := q.store.Put(userID, image)
	taskID, err := q.tasks.EnqueueChecked(task.Spec{
		Type:   task.TypePortfolioImport,
		Label:  "截图导入（助手）",
		UserID: userID,
		Import: &task.PortfolioImportSpec{ImportID: importID},
	})
	if err != nil {
		// Nothing will ever read this screenshot, so do not hold 8MB of it until
		// the entry expires.
		q.store.Drop(importID)
		return "", "", err
	}
	return taskID, importID, nil
}
