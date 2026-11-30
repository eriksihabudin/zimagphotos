package scheduler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"app/core"

	"github.com/robfig/cron/v3"
)

const maxHistoryEntries = 100

// ScheduleOptions holds per-schedule upload overrides when UseGlobalSettings is false.
type ScheduleOptions struct {
	Proxy                         string `json:"proxy"`
	UseQuota                      bool   `json:"useQuota"`
	Saver                         bool   `json:"saver"`
	Recursive                     bool   `json:"recursive"`
	ForceUpload                   bool   `json:"forceUpload"`
	PairLivePhotos                bool   `json:"pairLivePhotos"`
	SkipIncompleteLivePhotos      bool   `json:"skipIncompleteLivePhotos"`
	UpdateExistingPhotosToLive    bool   `json:"updateExistingPhotosToLive"`
	UploadThreads                 int    `json:"uploadThreads"`
	DeleteFromHost                bool   `json:"deleteFromHost"`
	DisableUnsupportedFilesFilter bool   `json:"disableUnsupportedFilesFilter"`
	SetDateFromFilename           bool   `json:"setDateFromFilename"`
	ExcludePattern                string `json:"excludePattern"`
	AlbumName                     string `json:"albumName"`
	AlbumAutoMode                 bool   `json:"albumAutoMode"`
}

// ToUploadOptions converts ScheduleOptions into core.UploadOptions.
func (o ScheduleOptions) ToUploadOptions(account string) core.UploadOptions {
	threads := o.UploadThreads
	if threads < 1 {
		threads = 1
	}
	return core.UploadOptions{
		Api: core.ApiOptions{
			Account:  account,
			Proxy:    o.Proxy,
			Saver:    o.Saver,
			UseQuota: o.UseQuota,
		},
		Recursive:                     o.Recursive,
		ExcludePattern:                o.ExcludePattern,
		Threads:                       threads,
		ForceUpload:                   o.ForceUpload,
		DeleteFromHost:                o.DeleteFromHost,
		DisableUnsupportedFilesFilter: o.DisableUnsupportedFilesFilter,
		SetDateFromFilename:           o.SetDateFromFilename,
		PairLivePhotos:                o.PairLivePhotos,
		SkipIncompleteLivePhotos:      o.SkipIncompleteLivePhotos,
		UpdateExistingPhotosToLive:    o.UpdateExistingPhotosToLive,
		AlbumName:                     o.AlbumName,
		AlbumAutoMode:                 o.AlbumAutoMode,
	}
}

// Schedule represents a recurring folder backup job.
type Schedule struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Enabled           bool            `json:"enabled"`
	Cron              string          `json:"cron"`
	Paths             []string        `json:"paths"`
	Account           string          `json:"account"`
	UseGlobalSettings bool            `json:"useGlobalSettings"`
	Options           ScheduleOptions `json:"options"`
	LastRunAt         *time.Time      `json:"lastRunAt,omitempty"`
	LastStatus        string          `json:"lastStatus"`
	LastSummary       string          `json:"lastSummary,omitempty"`
	NextRunAt         *time.Time      `json:"nextRunAt,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

// RunHistoryEntry records a completed (or skipped/failed) upload run.
type RunHistoryEntry struct {
	ID            string    `json:"id"`
	Source        string    `json:"source"` // "manual" or "schedule"
	ScheduleID    string    `json:"scheduleId,omitempty"`
	ScheduleName  string    `json:"scheduleName,omitempty"`
	Account       string    `json:"account,omitempty"`
	Paths         []string  `json:"paths"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	DurationMs    int64     `json:"durationMs"`
	Status        string    `json:"status"` // "success", "partial", "failed", "cancelled", "skipped"
	TotalFiles    int       `json:"totalFiles"`
	UploadedCount int       `json:"uploadedCount"`
	SkippedCount  int       `json:"skippedCount"`
	FailedCount   int       `json:"failedCount"`
	TotalBytes    int64     `json:"totalBytes"`
	Message       string    `json:"message,omitempty"`
}

// TriggerFunc is called by the scheduler when a schedule should execute.
type TriggerFunc func(sched Schedule)

// Manager manages backup schedules, cron execution, and run history.
type Manager struct {
	mu            sync.RWMutex
	dataDir       string
	schedulesFile string
	historyFile   string
	schedules     []Schedule
	history       []RunHistoryEntry
	cron          *cron.Cron
	entryIDs      map[string]cron.EntryID
	parser        cron.Parser
	trigger       TriggerFunc
	onUpdate      func()
	logger        *slog.Logger
}

// NewManager creates a scheduler Manager storing state in dataDir.
func NewManager(dataDir string, trigger TriggerFunc, onUpdate func(), logger *slog.Logger) (*Manager, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create scheduler data dir: %w", err)
	}

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	m := &Manager{
		dataDir:       dataDir,
		schedulesFile: filepath.Join(dataDir, "schedules.json"),
		historyFile:   filepath.Join(dataDir, "history.json"),
		cron:          cron.New(cron.WithParser(parser)),
		entryIDs:      make(map[string]cron.EntryID),
		parser:        parser,
		trigger:       trigger,
		onUpdate:      onUpdate,
		logger:        logger,
	}

	if err := m.load(); err != nil {
		return nil, err
	}
	m.syncCronLocked()
	return m, nil
}

// Start begins the cron background loop.
func (m *Manager) Start() {
	m.cron.Start()
}

// Stop halts the cron background loop.
func (m *Manager) Stop() {
	ctx := m.cron.Stop()
	<-ctx.Done()
}

// ValidateCron checks a cron expression and returns the next n scheduled times.
func (m *Manager) ValidateCron(expr string, count int) ([]time.Time, error) {
	sched, err := m.parser.Parse(expr)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		count = 3
	}
	next := make([]time.Time, 0, count)
	t := time.Now()
	for i := 0; i < count; i++ {
		t = sched.Next(t)
		next = append(next, t)
	}
	return next, nil
}

// ListSchedules returns all schedules with fresh NextRunAt timestamps.
func (m *Manager) ListSchedules() []Schedule {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]Schedule, len(m.schedules))
	for i, s := range m.schedules {
		if entryID, ok := m.entryIDs[s.ID]; ok {
			entry := m.cron.Entry(entryID)
			if !entry.Next.IsZero() {
				next := entry.Next
				s.NextRunAt = &next
			}
		} else {
			s.NextRunAt = nil
		}
		out[i] = s
	}
	return out
}

// GetSchedule returns a single schedule by ID.
func (m *Manager) GetSchedule(id string) (Schedule, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.schedules {
		if s.ID == id {
			if entryID, ok := m.entryIDs[s.ID]; ok {
				entry := m.cron.Entry(entryID)
				if !entry.Next.IsZero() {
					next := entry.Next
					s.NextRunAt = &next
				}
			}
			return s, true
		}
	}
	return Schedule{}, false
}

// CreateSchedule validates, saves, and schedules a new backup job.
func (m *Manager) CreateSchedule(input Schedule) (Schedule, error) {
	if input.Name == "" {
		return Schedule{}, fmt.Errorf("schedule name is required")
	}
	if len(input.Paths) == 0 {
		return Schedule{}, fmt.Errorf("at least one folder or file path is required")
	}
	if _, err := m.parser.Parse(input.Cron); err != nil {
		return Schedule{}, fmt.Errorf("invalid cron expression: %w", err)
	}

	now := time.Now()
	input.ID = newID()
	input.LastStatus = "idle"
	input.CreatedAt = now
	input.UpdatedAt = now
	if input.Options.UploadThreads < 1 {
		input.Options.UploadThreads = 3
	}

	m.mu.Lock()
	m.schedules = append(m.schedules, input)
	m.syncCronLocked()
	err := m.saveSchedulesLocked()
	m.mu.Unlock()
	if err != nil {
		return Schedule{}, err
	}
	m.notifyUpdate()
	created, _ := m.GetSchedule(input.ID)
	return created, nil
}

// UpdateSchedule updates an existing schedule by ID.
func (m *Manager) UpdateSchedule(id string, input Schedule) (Schedule, error) {
	if input.Name == "" {
		return Schedule{}, fmt.Errorf("schedule name is required")
	}
	if len(input.Paths) == 0 {
		return Schedule{}, fmt.Errorf("at least one folder or file path is required")
	}
	if _, err := m.parser.Parse(input.Cron); err != nil {
		return Schedule{}, fmt.Errorf("invalid cron expression: %w", err)
	}

	m.mu.Lock()
	idx := -1
	for i, s := range m.schedules {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		m.mu.Unlock()
		return Schedule{}, fmt.Errorf("schedule not found")
	}

	existing := m.schedules[idx]
	input.ID = existing.ID
	input.CreatedAt = existing.CreatedAt
	input.LastRunAt = existing.LastRunAt
	input.LastStatus = existing.LastStatus
	input.LastSummary = existing.LastSummary
	input.UpdatedAt = time.Now()
	if input.Options.UploadThreads < 1 {
		input.Options.UploadThreads = 3
	}

	m.schedules[idx] = input
	m.syncCronLocked()
	err := m.saveSchedulesLocked()
	m.mu.Unlock()
	if err != nil {
		return Schedule{}, err
	}
	m.notifyUpdate()
	updated, _ := m.GetSchedule(id)
	return updated, nil
}

// ToggleSchedule enables or disables a schedule.
func (m *Manager) ToggleSchedule(id string, enabled bool) (Schedule, error) {
	m.mu.Lock()
	idx := -1
	for i, s := range m.schedules {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		m.mu.Unlock()
		return Schedule{}, fmt.Errorf("schedule not found")
	}
	m.schedules[idx].Enabled = enabled
	m.schedules[idx].UpdatedAt = time.Now()
	m.syncCronLocked()
	err := m.saveSchedulesLocked()
	m.mu.Unlock()
	if err != nil {
		return Schedule{}, err
	}
	m.notifyUpdate()
	updated, _ := m.GetSchedule(id)
	return updated, nil
}

// DeleteSchedule removes a schedule by ID.
func (m *Manager) DeleteSchedule(id string) error {
	m.mu.Lock()
	idx := -1
	for i, s := range m.schedules {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		m.mu.Unlock()
		return fmt.Errorf("schedule not found")
	}
	m.schedules = append(m.schedules[:idx], m.schedules[idx+1:]...)
	m.syncCronLocked()
	err := m.saveSchedulesLocked()
	m.mu.Unlock()
	if err != nil {
		return err
	}
	m.notifyUpdate()
	return nil
}

// TriggerNow runs a schedule immediately in a goroutine.
func (m *Manager) TriggerNow(id string) error {
	sched, ok := m.GetSchedule(id)
	if !ok {
		return fmt.Errorf("schedule not found")
	}
	if m.trigger != nil {
		go m.trigger(sched)
	}
	return nil
}

// MarkScheduleStatus updates the last run status of a schedule.
func (m *Manager) MarkScheduleStatus(id string, status string, summary string, runTime time.Time) {
	m.mu.Lock()
	for i, s := range m.schedules {
		if s.ID == id {
			m.schedules[i].LastStatus = status
			m.schedules[i].LastSummary = summary
			if !runTime.IsZero() {
				t := runTime
				m.schedules[i].LastRunAt = &t
			}
			break
		}
	}
	_ = m.saveSchedulesLocked()
	m.mu.Unlock()
	m.notifyUpdate()
}

// AddHistory prepends a run history entry and persists it.
func (m *Manager) AddHistory(entry RunHistoryEntry) {
	if entry.ID == "" {
		entry.ID = newID()
	}
	m.mu.Lock()
	m.history = append([]RunHistoryEntry{entry}, m.history...)
	if len(m.history) > maxHistoryEntries {
		m.history = m.history[:maxHistoryEntries]
	}
	_ = m.saveHistoryLocked()
	m.mu.Unlock()
	m.notifyUpdate()
}

// ListHistory returns the stored run history (newest first).
func (m *Manager) ListHistory() []RunHistoryEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]RunHistoryEntry, len(m.history))
	copy(out, m.history)
	return out
}

// ClearHistory deletes all run history entries.
func (m *Manager) ClearHistory() error {
	m.mu.Lock()
	m.history = nil
	err := m.saveHistoryLocked()
	m.mu.Unlock()
	if err == nil {
		m.notifyUpdate()
	}
	return err
}

func (m *Manager) syncCronLocked() {
	for id, entryID := range m.entryIDs {
		m.cron.Remove(entryID)
		delete(m.entryIDs, id)
	}
	for _, s := range m.schedules {
		if !s.Enabled {
			continue
		}
		schedID := s.ID
		entryID, err := m.cron.AddFunc(s.Cron, func() {
			current, ok := m.GetSchedule(schedID)
			if !ok || !current.Enabled {
				return
			}
			if m.trigger != nil {
				m.trigger(current)
			}
		})
		if err != nil {
			m.logger.Error("failed to register cron schedule", "id", s.ID, "cron", s.Cron, "err", err)
			continue
		}
		m.entryIDs[s.ID] = entryID
	}
}

func (m *Manager) load() error {
	if data, err := os.ReadFile(m.schedulesFile); err == nil && len(data) > 0 {
		if err := json.Unmarshal(data, &m.schedules); err != nil {
			m.logger.Warn("failed to parse schedules.json, starting empty", "err", err)
			m.schedules = nil
		}
	}
	if data, err := os.ReadFile(m.historyFile); err == nil && len(data) > 0 {
		if err := json.Unmarshal(data, &m.history); err != nil {
			m.logger.Warn("failed to parse history.json, starting empty", "err", err)
			m.history = nil
		}
	}
	return nil
}

func (m *Manager) saveSchedulesLocked() error {
	data, err := json.MarshalIndent(m.schedules, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(m.schedulesFile, data)
}

func (m *Manager) saveHistoryLocked() error {
	data, err := json.MarshalIndent(m.history, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(m.historyFile, data)
}

func (m *Manager) notifyUpdate() {
	if m.onUpdate != nil {
		m.onUpdate()
	}
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, path)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
