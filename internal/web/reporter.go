package web

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"app/core"
)

// SSEEvent represents a server-sent event payload.
type SSEEvent struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

// RunContext describes who initiated the current upload run.
type RunContext struct {
	Source       string   `json:"source"` // "manual", "browser", or "schedule"
	ScheduleID   string   `json:"scheduleId,omitempty"`
	ScheduleName string   `json:"scheduleName,omitempty"`
	Account      string   `json:"account,omitempty"`
	Paths        []string `json:"paths,omitempty"`
	TempDir      string   `json:"-"`
}

// UploadSnapshot holds the current or last upload run state for late-joining UI clients.
type UploadSnapshot struct {
	IsUploading     bool                        `json:"isUploading"`
	RunContext      RunContext                  `json:"runContext"`
	StartTime       int64                       `json:"startTime"`
	TotalFiles      int                         `json:"totalFiles"`
	UploadedFiles   int                         `json:"uploadedFiles"`
	TotalBytes      int64                       `json:"totalBytes"`
	UploadedBytes   int64                       `json:"uploadedBytes"`
	Threads         map[int]core.ThreadStatus   `json:"threads"`
	Results         []core.FileUploadResult     `json:"results"`
	Warnings        []core.PreflightWarning     `json:"warnings"`
	AlbumStatus     *core.AlbumStatus           `json:"albumStatus"`
	IsCreatingAlbum bool                        `json:"isCreatingAlbum"`
	AlbumErrors     []core.AlbumError           `json:"albumErrors"`
	UploadedCount   int                         `json:"uploadedCount"`
	SkippedCount    int                         `json:"skippedCount"`
	FailedCount     int                         `json:"failedCount"`
	Canceled        bool                        `json:"canceled"`
}

// SSEReporter implements core.UploadReporter and broadcasts events to SSE subscribers.
type SSEReporter struct {
	mu           sync.RWMutex
	clients      map[chan []byte]struct{}
	snapshot     UploadSnapshot
	bytesAdjust  int64
	baseBytes    int64
	onRunFinish  func(UploadSnapshot)
}

// NewSSEReporter creates a new SSEReporter.
func NewSSEReporter(onRunFinish func(UploadSnapshot)) *SSEReporter {
	return &SSEReporter{
		clients:     make(map[chan []byte]struct{}),
		onRunFinish: onRunFinish,
		snapshot: UploadSnapshot{
			Threads: make(map[int]core.ThreadStatus),
		},
	}
}

// Subscribe registers a new SSE client channel.
func (r *SSEReporter) Subscribe() chan []byte {
	ch := make(chan []byte, 128)
	r.mu.Lock()
	r.clients[ch] = struct{}{}
	r.mu.Unlock()
	return ch
}

// Unsubscribe removes an SSE client channel.
func (r *SSEReporter) Unsubscribe(ch chan []byte) {
	r.mu.Lock()
	if _, ok := r.clients[ch]; ok {
		delete(r.clients, ch)
		close(ch)
	}
	r.mu.Unlock()
}

// SetRunContext sets metadata for the upcoming upload run.
func (r *SSEReporter) SetRunContext(ctx RunContext) {
	r.mu.Lock()
	r.snapshot.RunContext = ctx
	r.snapshot.Canceled = false
	r.mu.Unlock()
}

// MarkCanceled marks the active run as canceled.
func (r *SSEReporter) MarkCanceled() {
	r.mu.Lock()
	r.snapshot.Canceled = true
	r.mu.Unlock()
}

// Snapshot returns a copy of the current upload state.
func (r *SSEReporter) Snapshot() UploadSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cp := r.snapshot
	cp.Threads = make(map[int]core.ThreadStatus, len(r.snapshot.Threads))
	for k, v := range r.snapshot.Threads {
		cp.Threads[k] = v
	}
	cp.Results = append([]core.FileUploadResult(nil), r.snapshot.Results...)
	cp.Warnings = append([]core.PreflightWarning(nil), r.snapshot.Warnings...)
	cp.AlbumErrors = append([]core.AlbumError(nil), r.snapshot.AlbumErrors...)
	if r.snapshot.AlbumStatus != nil {
		as := *r.snapshot.AlbumStatus
		cp.AlbumStatus = &as
	}
	return cp
}

// BroadcastCustom sends a custom named event (e.g., scheduleUpdated) to all SSE clients.
func (r *SSEReporter) BroadcastCustom(event string, data any) {
	r.broadcast(event, data)
}

func (r *SSEReporter) broadcast(event string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, payload))

	r.mu.RLock()
	for ch := range r.clients {
		select {
		case ch <- frame:
		default:
			// Drop slow consumer frame rather than blocking upload workers.
		}
	}
	r.mu.RUnlock()
}

func (r *SSEReporter) UploadStart(start core.UploadBatchStart) {
	r.mu.Lock()
	ctx := r.snapshot.RunContext
	r.bytesAdjust = 0
	r.baseBytes = start.TotalBytes
	r.snapshot = UploadSnapshot{
		IsUploading: true,
		RunContext:  ctx,
		StartTime:   time.Now().UnixMilli(),
		TotalFiles:  start.Total,
		TotalBytes:  start.TotalBytes,
		Threads:     make(map[int]core.ThreadStatus),
	}
	r.mu.Unlock()

	r.broadcast("uploadStart", map[string]any{
		"Total":      start.Total,
		"TotalBytes": start.TotalBytes,
		"RunContext": ctx,
	})
}

func (r *SSEReporter) UploadStop() {
	r.mu.Lock()
	r.snapshot.IsUploading = false
	r.snapshot.IsCreatingAlbum = false
	snap := r.snapshot
	snap.Threads = make(map[int]core.ThreadStatus, len(r.snapshot.Threads))
	for k, v := range r.snapshot.Threads {
		snap.Threads[k] = v
	}
	snap.Results = append([]core.FileUploadResult(nil), r.snapshot.Results...)
	snap.Warnings = append([]core.PreflightWarning(nil), r.snapshot.Warnings...)
	r.mu.Unlock()

	r.broadcast("uploadStop", struct{}{})
	if r.onRunFinish != nil {
		r.onRunFinish(snap)
	}
}

func (r *SSEReporter) TotalBytes(total int64) {
	r.mu.Lock()
	r.baseBytes = total
	adjusted := total + r.bytesAdjust
	if adjusted < 0 {
		adjusted = 0
	}
	r.snapshot.TotalBytes = adjusted
	r.mu.Unlock()

	r.broadcast("uploadTotalBytes", total)
}

func (r *SSEReporter) TotalBytesDelta(delta int64) {
	r.mu.Lock()
	r.bytesAdjust += delta
	next := r.snapshot.TotalBytes + delta
	if next < 0 {
		next = 0
	}
	r.snapshot.TotalBytes = next
	r.mu.Unlock()

	r.broadcast("uploadTotalBytesDelta", delta)
}

func (r *SSEReporter) Warning(warning core.PreflightWarning) {
	r.mu.Lock()
	r.snapshot.Warnings = append(r.snapshot.Warnings, warning)
	r.mu.Unlock()

	r.broadcast("uploadWarning", warning)
}

func (r *SSEReporter) ThreadStatus(status core.ThreadStatus) {
	r.mu.Lock()
	r.snapshot.Threads[status.WorkerID] = status
	r.mu.Unlock()

	r.broadcast("threadStatus", status)
}

func (r *SSEReporter) FileResult(result core.FileUploadResult) {
	r.mu.Lock()
	r.snapshot.Results = append(r.snapshot.Results, result)
	r.snapshot.UploadedFiles++
	switch {
	case result.IsError:
		r.snapshot.FailedCount++
	case result.Skipped:
		r.snapshot.SkippedCount++
	default:
		r.snapshot.UploadedCount++
	}
	r.mu.Unlock()

	r.broadcast("fileUploadResult", result)
}

func (r *SSEReporter) AlbumProgress(status core.AlbumStatus) {
	r.mu.Lock()
	st := status
	r.snapshot.AlbumStatus = &st
	r.snapshot.IsCreatingAlbum = true
	r.mu.Unlock()

	r.broadcast("albumProgress", status)
}

func (r *SSEReporter) AlbumComplete(status core.AlbumStatus) {
	r.mu.Lock()
	st := status
	r.snapshot.AlbumStatus = &st
	r.snapshot.IsCreatingAlbum = false
	r.mu.Unlock()

	r.broadcast("albumComplete", status)
}

func (r *SSEReporter) AlbumError(errInfo core.AlbumError) {
	r.mu.Lock()
	r.snapshot.AlbumErrors = append(r.snapshot.AlbumErrors, errInfo)
	r.snapshot.IsCreatingAlbum = false
	r.mu.Unlock()

	r.broadcast("albumError", errInfo)
}
