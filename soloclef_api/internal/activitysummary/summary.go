package activitysummary

import (
	"fmt"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Row is one logs row, as the summary's query returns it.
type Row struct {
	ID        int64
	Status    string
	Level     string
	Message   string
	Source    *string
	CreatedAt time.Time
	// Metadata is the log_metadata column as stored. It is kept as text so the
	// key order survives into the answer.
	Metadata []byte
}

// Status values of a log; only these two are read here.
const (
	statusInProgress = "IN_PROGRESS"
	statusFailed     = "FAILED"
)

// recentFailureLimit caps recent_failures.
const recentFailureLimit = 10

// unknownTaskName is what a summary entry whose metadata names no task is
// called.
const unknownTaskName = "Unknown"

// Build is the summary, key for key and in the order clients read.
//
// The rows must arrive newest first, as the route's ORDER BY created_at DESC
// gives them, because that order decides the order of the counter keys and
// which ten failures are reported.
func Build(rows []Row, hours int64) (*wirejson.Object, error) {
	byStatus := wirejson.NewObject()
	byLevel := wirejson.NewObject()
	bySource := wirejson.NewObject()
	activeTasks := []any{}
	recentFailures := []any{}

	for _, row := range rows {
		increment(byStatus, row.Status)
		increment(byLevel, row.Level)
		// `if log.source:` — an empty string is not counted either.
		if row.Source != nil && *row.Source != "" {
			increment(bySource, *row.Source)
		}

		metadata, err := readMetadata(row)
		if err != nil {
			return nil, err
		}

		switch row.Status {
		case statusInProgress:
			task := wirejson.NewObject()
			task.Set("id", row.ID)
			task.Set("task_name", metadata.taskName)
			task.Set("message", row.Message)
			task.Set("started_at", wirejson.DateTimeOffset(row.CreatedAt))
			task.Set("source", sourceOrNil(row.Source))
			task.Set("document_id", metadata.documentID)
			task.Set("connector_id", metadata.connectorID)
			activeTasks = append(activeTasks, task)
		case statusFailed:
			if len(recentFailures) >= recentFailureLimit {
				break
			}
			failure := wirejson.NewObject()
			failure.Set("id", row.ID)
			failure.Set("task_name", metadata.taskName)
			failure.Set("message", row.Message)
			failure.Set("failed_at", wirejson.DateTimeOffset(row.CreatedAt))
			failure.Set("source", sourceOrNil(row.Source))
			failure.Set("error_details", metadata.errorDetails)
			recentFailures = append(recentFailures, failure)
		}
	}

	summary := wirejson.NewObject()
	summary.Set("total_logs", len(rows))
	summary.Set("time_window_hours", hours)
	summary.Set("by_status", byStatus)
	summary.Set("by_level", byLevel)
	summary.Set("by_source", bySource)
	summary.Set("active_tasks", activeTasks)
	summary.Set("recent_failures", recentFailures)
	return summary, nil
}

func increment(counter *wirejson.Object, key string) {
	current, _ := counter.Get(key)
	count, _ := current.(int)
	counter.Set(key, count+1)
}

func sourceOrNil(source *string) any {
	if source == nil {
		return nil
	}
	return *source
}

// metadataFields are the four values the route reads out of log_metadata.
type metadataFields struct {
	// taskName is whatever the metadata holds under that key, not necessarily
	// a string: the value is passed through untouched.
	taskName     any
	documentID   any
	connectorID  any
	errorDetails any
}

// readMetadata reads the four values. An absent or empty log_metadata yields
// the same values as no metadata at all; metadata that is not an object is
// an error rather than a quietly different answer.
func readMetadata(row Row) (metadataFields, error) {
	fields := metadataFields{taskName: unknownTaskName}
	if len(row.Metadata) == 0 {
		return fields, nil
	}
	value, err := wirejson.Decode(row.Metadata)
	if err != nil {
		return metadataFields{}, fmt.Errorf("log %d has unreadable metadata: %w", row.ID, err)
	}
	if value == nil {
		return fields, nil
	}
	object, isObject := value.(*wirejson.Object)
	if !isObject {
		return metadataFields{}, fmt.Errorf("log %d has metadata that is not an object", row.ID)
	}
	if object.Len() == 0 {
		return fields, nil
	}
	if taskName := object.GetOrNil("task_name"); taskName != nil {
		fields.taskName = taskName
	}
	fields.documentID = object.GetOrNil("document_id")
	fields.connectorID = object.GetOrNil("connector_id")
	fields.errorDetails = object.GetOrNil("error_details")
	return fields, nil
}
