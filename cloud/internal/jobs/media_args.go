package jobs

import (
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// QueueMedia is the media worker's queue. Only `nexiq-cloud media-worker`
// works it: ffmpeg never competes with housekeeping or email for a
// process, and the API only ever enqueues.
const QueueMedia = "media"

// oncePending allows one job per arguments waiting or running, and a new one
// after it finished (a retry of an item that failed).
var oncePending = river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}}

// ProcessMediaArgs asks the media worker to check, hash and transcode a
// media item's stored original.
type ProcessMediaArgs struct {
	OrgID   string `json:"org_id"`
	MediaID string `json:"media_id"`
	// SourceKey is the uploaded file in storage.
	SourceKey string `json:"source_key"`
}

// Kind implements river.JobArgs.
func (ProcessMediaArgs) Kind() string { return "process_media" }

// InsertOpts implements river.JobArgsWithInsertOpts: once per item at a time.
func (ProcessMediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMedia, MaxAttempts: 5, UniqueOpts: oncePending}
}

// ImportMediaArgs asks the media worker to fetch a media item's URL (a web
// link, or a data: URL from before P8) into storage, then process it.
type ImportMediaArgs struct {
	OrgID   string `json:"org_id"`
	MediaID string `json:"media_id"`
}

// Kind implements river.JobArgs.
func (ImportMediaArgs) Kind() string { return "import_media" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ImportMediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMedia, MaxAttempts: 5, UniqueOpts: oncePending}
}

// OptimizeVideo720Args adds a rendition to an already published video.
type OptimizeVideo720Args struct {
	OrgID   string `json:"org_id"`
	MediaID string `json:"media_id"`
}

func (OptimizeVideo720Args) Kind() string { return "optimize_video_720" }

func (OptimizeVideo720Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMedia, MaxAttempts: 5, UniqueOpts: oncePending}
}
