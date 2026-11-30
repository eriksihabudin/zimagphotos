package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/core"
	"app/internal/scheduler"
)

// ServerConfig configures the web server.
type ServerConfig struct {
	Version     string
	DataDir     string
	BrowseRoots []RootInfo
	Assets      embed.FS
	Logger      *slog.Logger
}

// Server serves the gotohp Web UI and REST/SSE API.
type Server struct {
	cfg           ServerConfig
	configManager *core.ConfigManager
	reporter      *SSEReporter
	uploadManager *core.UploadManager
	scheduler     *scheduler.Manager
	runMu         sync.Mutex
	logger        *slog.Logger
	mux           *http.ServeMux
}

// NewServer initializes the web server, upload manager, and backup scheduler.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	s := &Server{
		cfg:           cfg,
		configManager: &core.ConfigManager{},
		logger:        cfg.Logger,
		mux:           http.NewServeMux(),
	}

	s.reporter = NewSSEReporter(s.handleRunFinished)
	s.uploadManager = core.NewUploadManager(s.reporter, cfg.Logger)

	schedMgr, err := scheduler.NewManager(
		cfg.DataDir,
		s.triggerScheduledBackup,
		func() {
			s.reporter.BroadcastCustom("scheduleUpdated", map[string]any{"ts": time.Now().UnixMilli()})
		},
		cfg.Logger,
	)
	if err != nil {
		return nil, fmt.Errorf("init scheduler: %w", err)
	}
	s.scheduler = schedMgr
	s.registerRoutes()
	return s, nil
}

// StartScheduler begins background cron jobs.
func (s *Server) StartScheduler() {
	s.scheduler.Start()
}

// StopScheduler stops background cron jobs cleanly.
func (s *Server) StopScheduler() {
	s.scheduler.Stop()
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() {
	// Info & SSE
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("GET /api/events", s.handleSSE)

	// Accounts
	s.mux.HandleFunc("GET /api/accounts", s.handleGetAccounts)
	s.mux.HandleFunc("POST /api/accounts/google", s.handleAddGoogleAccount)
	s.mux.HandleFunc("POST /api/accounts/credentials", s.handleAddCredentials)
	s.mux.HandleFunc("POST /api/accounts/select", s.handleSelectAccount)
	s.mux.HandleFunc("POST /api/accounts/token-binding", s.handleTokenBinding)
	s.mux.HandleFunc("DELETE /api/accounts/{email}", s.handleRemoveAccount)

	// Settings
	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)

	// Uploads
	s.mux.HandleFunc("GET /api/upload/status", s.handleUploadStatus)
	s.mux.HandleFunc("POST /api/upload/start", s.handleUploadStart)
	s.mux.HandleFunc("POST /api/upload/browser", s.handleBrowserUpload)
	s.mux.HandleFunc("POST /api/upload/cancel", s.handleUploadCancel)

	// Filesystem browser
	s.mux.HandleFunc("GET /api/fs/roots", s.handleFSRoots)
	s.mux.HandleFunc("GET /api/fs/list", s.handleFSList)
	s.mux.HandleFunc("GET /api/fs/preview", s.handleFSPreview)

	// Backup schedules & history
	s.mux.HandleFunc("GET /api/schedules", s.handleListSchedules)
	s.mux.HandleFunc("POST /api/schedules", s.handleCreateSchedule)
	s.mux.HandleFunc("POST /api/schedules/validate-cron", s.handleValidateCron)
	s.mux.HandleFunc("GET /api/schedules/history", s.handleListHistory)
	s.mux.HandleFunc("DELETE /api/schedules/history", s.handleClearHistory)
	s.mux.HandleFunc("PUT /api/schedules/{id}", s.handleUpdateSchedule)
	s.mux.HandleFunc("DELETE /api/schedules/{id}", s.handleDeleteSchedule)
	s.mux.HandleFunc("POST /api/schedules/{id}/toggle", s.handleToggleSchedule)
	s.mux.HandleFunc("POST /api/schedules/{id}/run", s.handleRunSchedule)

	// Embedded SPA static files
	s.mux.Handle("/", s.spaHandler())
}

func (s *Server) spaHandler() http.Handler {
	sub, err := fs.Sub(s.cfg.Assets, "frontend/dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "API endpoint not found")
			return
		}
		cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
		if cleanPath == "" || cleanPath == "." {
			cleanPath = "index.html"
		}
		if f, err := sub.Open(cleanPath); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback
		indexData, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexData)
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	snap := s.reporter.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     s.cfg.Version,
		"configPath":  core.ConfigPath,
		"dataDir":     s.cfg.DataDir,
		"browseRoots": s.cfg.BrowseRoots,
		"isUploading": snap.IsUploading,
		"runContext":  snap.RunContext,
	})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := s.reporter.Subscribe()
	defer s.reporter.Unsubscribe(ch)

	// Send initial snapshot so reconnecting clients immediately sync.
	if initData, err := json.Marshal(s.reporter.Snapshot()); err == nil {
		_, _ = fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", initData)
		flusher.Flush()
	}

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			_, _ = w.Write(msg)
			flusher.Flush()
		case <-ticker.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func (s *Server) handleGetAccounts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.configManager.GetAccounts())
}

func (s *Server) handleAddGoogleAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OAuthToken string `json:"oauthToken"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, err := s.configManager.AddGoogleAccount(body.OAuthToken)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":    email,
		"accounts": s.configManager.GetAccounts(),
	})
}

func (s *Server) handleAddCredentials(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Credential string `json:"credential"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.configManager.AddCredentials(body.Credential); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.configManager.GetAccounts())
}

func (s *Server) handleSelectAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.configManager.SetSelected(body.Email)
	writeJSON(w, http.StatusOK, s.configManager.GetAccounts())
}

func (s *Server) handleTokenBinding(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.configManager.AddTokenBindingAliasFromADB(body.Email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.configManager.GetAccounts())
}

func (s *Server) handleRemoveAccount(w http.ResponseWriter, r *http.Request) {
	email, err := url.PathUnescape(r.PathValue("email"))
	if err != nil || email == "" {
		writeError(w, http.StatusBadRequest, "invalid email")
		return
	}
	if err := s.configManager.RemoveCredentials(email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.configManager.GetAccounts())
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	prefs := s.configManager.GetSettings()
	prefs.AlbumName = s.configManager.GetAlbumName()
	prefs.AlbumAutoMode = s.configManager.GetAlbumAutoMode()
	writeJSON(w, http.StatusOK, prefs)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body core.Preferences
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.configManager.SetProxy(body.Proxy)
	s.configManager.SetUseQuota(body.UseQuota)
	s.configManager.SetSaver(body.Saver)
	s.configManager.SetRecursive(body.Recursive)
	s.configManager.SetForceUpload(body.ForceUpload)
	s.configManager.SetPairLivePhotos(body.PairLivePhotos)
	s.configManager.SetSkipIncompleteLivePhotos(body.SkipIncompleteLivePhotos)
	s.configManager.SetUpdateExistingPhotosToLive(body.UpdateExistingPhotosToLive)
	if body.UploadThreads < 1 {
		body.UploadThreads = 1
	}
	s.configManager.SetUploadThreads(body.UploadThreads)
	s.configManager.SetDeleteFromHost(body.DeleteFromHost)
	s.configManager.SetDisableUnsupportedFilesFilter(body.DisableUnsupportedFilesFilter)
	s.configManager.SetSetDateFromFilename(body.SetDateFromFilename)
	s.configManager.SetExcludePattern(body.ExcludePattern)
	s.configManager.SetAlbumAutoMode(body.AlbumAutoMode)
	if !body.AlbumAutoMode {
		s.configManager.SetAlbumName(body.AlbumName)
	}

	updated := s.configManager.GetSettings()
	updated.AlbumName = s.configManager.GetAlbumName()
	updated.AlbumAutoMode = s.configManager.GetAlbumAutoMode()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.reporter.Snapshot())
}

func (s *Server) handleUploadStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths         []string `json:"paths"`
		Account       string   `json:"account"`
		AlbumName     *string  `json:"albumName"`
		AlbumAutoMode *bool    `json:"albumAutoMode"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(body.Paths) == 0 {
		writeError(w, http.StatusBadRequest, "no paths provided")
		return
	}
	for _, p := range body.Paths {
		if !IsPathAllowed(p, s.cfg.BrowseRoots) {
			writeError(w, http.StatusForbidden, fmt.Sprintf("path %q is outside allowed browse roots", p))
			return
		}
		if _, err := os.Stat(p); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("path %q not accessible: %v", p, err))
			return
		}
	}

	opts := s.configManager.SessionUploadOptions()
	if body.Account != "" {
		opts.Api.Account = body.Account
	}
	if body.AlbumAutoMode != nil {
		opts.AlbumAutoMode = *body.AlbumAutoMode
	}
	if body.AlbumName != nil && !opts.AlbumAutoMode {
		opts.AlbumName = *body.AlbumName
	}

	accountEmail := opts.Api.Account
	if accountEmail == "" {
		accountEmail = s.configManager.GetAccounts().Selected
	}
	if accountEmail == "" {
		writeError(w, http.StatusBadRequest, "no Google account selected; please add and select an account first")
		return
	}

	s.runMu.Lock()
	if s.uploadManager.IsRunning() {
		s.runMu.Unlock()
		writeError(w, http.StatusConflict, "an upload is already in progress")
		return
	}
	s.reporter.SetRunContext(RunContext{
		Source:  "manual",
		Account: accountEmail,
		Paths:   body.Paths,
	})
	go s.uploadManager.Upload(body.Paths, opts)
	s.runMu.Unlock()

	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleBrowserUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid multipart upload: %v", err))
		return
	}

	accountEmail := s.configManager.GetAccounts().Selected
	if accountEmail == "" {
		writeError(w, http.StatusBadRequest, "no Google account selected; please add and select an account first")
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "no files uploaded")
		return
	}

	tmpDir, err := os.MkdirTemp(s.cfg.DataDir, "browser-upload-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create temp dir: %v", err))
		return
	}

	var savedPaths []string
	for _, fh := range files {
		baseName := filepath.Base(fh.Filename)
		if baseName == "." || baseName == "" {
			continue
		}
		dstPath := filepath.Join(tmpDir, baseName)
		src, err := fh.Open()
		if err != nil {
			continue
		}
		dst, err := os.Create(dstPath)
		if err != nil {
			_ = src.Close()
			continue
		}
		_, copyErr := io.Copy(dst, src)
		_ = src.Close()
		_ = dst.Close()
		if copyErr == nil {
			savedPaths = append(savedPaths, dstPath)
		}
	}

	if len(savedPaths) == 0 {
		_ = os.RemoveAll(tmpDir)
		writeError(w, http.StatusBadRequest, "failed to stage uploaded files")
		return
	}

	opts := s.configManager.SessionUploadOptions()
	if v := r.FormValue("albumAutoMode"); v == "true" {
		opts.AlbumAutoMode = true
	} else if v == "false" {
		opts.AlbumAutoMode = false
	}
	if v := r.FormValue("albumName"); v != "" && !opts.AlbumAutoMode {
		opts.AlbumName = v
	}
	// Never delete staged temp files via DeleteFromHost; handleRunFinished cleans tmpDir.
	opts.DeleteFromHost = false

	s.runMu.Lock()
	if s.uploadManager.IsRunning() {
		s.runMu.Unlock()
		_ = os.RemoveAll(tmpDir)
		writeError(w, http.StatusConflict, "an upload is already in progress")
		return
	}
	s.reporter.SetRunContext(RunContext{
		Source:  "browser",
		Account: accountEmail,
		Paths:   savedPaths,
		TempDir: tmpDir,
	})
	go s.uploadManager.Upload(savedPaths, opts)
	s.runMu.Unlock()

	writeJSON(w, http.StatusAccepted, map[string]any{
		"started":   true,
		"fileCount": len(savedPaths),
	})
}

func (s *Server) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	s.reporter.MarkCanceled()
	s.uploadManager.Cancel()
	writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
}

func (s *Server) handleFSRoots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"roots": s.cfg.BrowseRoots})
}

func (s *Server) handleFSList(w http.ResponseWriter, r *http.Request) {
	dirPath := r.URL.Query().Get("path")
	showHidden := r.URL.Query().Get("showHidden") == "true"
	resp, err := ListDirectory(dirPath, s.cfg.BrowseRoots, showHidden)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"schedules": s.scheduler.ListSchedules()})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var body scheduler.Schedule
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, p := range body.Paths {
		if !IsPathAllowed(p, s.cfg.BrowseRoots) {
			writeError(w, http.StatusForbidden, fmt.Sprintf("path %q is outside allowed browse roots", p))
			return
		}
	}
	created, err := s.scheduler.CreateSchedule(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body scheduler.Schedule
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, p := range body.Paths {
		if !IsPathAllowed(p, s.cfg.BrowseRoots) {
			writeError(w, http.StatusForbidden, fmt.Sprintf("path %q is outside allowed browse roots", p))
			return
		}
	}
	updated, err := s.scheduler.UpdateSchedule(id, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.scheduler.DeleteSchedule(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleToggleSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.scheduler.ToggleSchedule(id, body.Enabled)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRunSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.uploadManager.IsRunning() {
		writeError(w, http.StatusConflict, "an upload is already in progress")
		return
	}
	if err := s.scheduler.TriggerNow(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"triggered": true})
}

func (s *Server) handleValidateCron(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Cron string `json:"cron"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	nextRuns, err := s.scheduler.ValidateCron(body.Cron, 3)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":    true,
		"nextRuns": nextRuns,
	})
}

func (s *Server) handleListHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"history": s.scheduler.ListHistory()})
}

func (s *Server) handleClearHistory(w http.ResponseWriter, r *http.Request) {
	if err := s.scheduler.ClearHistory(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}

func (s *Server) triggerScheduledBackup(sched scheduler.Schedule) {
	now := time.Now()
	account := sched.Account
	if account == "" {
		account = s.configManager.GetAccounts().Selected
	}
	if account == "" {
		msg := "No Google account selected"
		s.scheduler.MarkScheduleStatus(sched.ID, "failed", msg, now)
		s.scheduler.AddHistory(scheduler.RunHistoryEntry{
			Source:       "schedule",
			ScheduleID:   sched.ID,
			ScheduleName: sched.Name,
			Paths:        sched.Paths,
			StartedAt:    now,
			FinishedAt:   now,
			Status:       "failed",
			Message:      msg,
		})
		return
	}

	var opts core.UploadOptions
	if sched.UseGlobalSettings {
		opts = s.configManager.SessionUploadOptions()
		opts.Api.Account = account
	} else {
		opts = sched.Options.ToUploadOptions(account)
	}

	s.runMu.Lock()
	if s.uploadManager.IsRunning() {
		s.runMu.Unlock()
		msg := "Skipped: another upload was already in progress"
		s.scheduler.MarkScheduleStatus(sched.ID, "skipped", msg, now)
		s.scheduler.AddHistory(scheduler.RunHistoryEntry{
			Source:       "schedule",
			ScheduleID:   sched.ID,
			ScheduleName: sched.Name,
			Account:      account,
			Paths:        sched.Paths,
			StartedAt:    now,
			FinishedAt:   now,
			Status:       "skipped",
			Message:      msg,
		})
		return
	}

	s.scheduler.MarkScheduleStatus(sched.ID, "running", "Backup in progress", now)
	s.reporter.SetRunContext(RunContext{
		Source:       "schedule",
		ScheduleID:   sched.ID,
		ScheduleName: sched.Name,
		Account:      account,
		Paths:        sched.Paths,
	})
	s.runMu.Unlock()

	// Run synchronously inside this scheduled goroutine.
	s.uploadManager.Upload(sched.Paths, opts)
}

func (s *Server) handleRunFinished(snap UploadSnapshot) {
	if snap.RunContext.TempDir != "" {
		_ = os.RemoveAll(snap.RunContext.TempDir)
	}

	finishedAt := time.Now()
	startedAt := finishedAt
	if snap.StartTime > 0 {
		startedAt = time.UnixMilli(snap.StartTime)
	}
	durationMs := finishedAt.Sub(startedAt).Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}

	status := "success"
	switch {
	case snap.Canceled:
		status = "cancelled"
	case snap.FailedCount > 0 && snap.UploadedCount == 0 && snap.SkippedCount == 0:
		status = "failed"
	case snap.FailedCount > 0:
		status = "partial"
	}

	summary := fmt.Sprintf("Uploaded %d, Skipped %d, Failed %d", snap.UploadedCount, snap.SkippedCount, snap.FailedCount)
	if snap.RunContext.ScheduleID != "" {
		s.scheduler.MarkScheduleStatus(snap.RunContext.ScheduleID, status, summary, startedAt)
	}

	s.scheduler.AddHistory(scheduler.RunHistoryEntry{
		Source:        snap.RunContext.Source,
		ScheduleID:    snap.RunContext.ScheduleID,
		ScheduleName:  snap.RunContext.ScheduleName,
		Account:       snap.RunContext.Account,
		Paths:         snap.RunContext.Paths,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		DurationMs:    durationMs,
		Status:        status,
		TotalFiles:    snap.TotalFiles,
		UploadedCount: snap.UploadedCount,
		SkippedCount:  snap.SkippedCount,
		FailedCount:   snap.FailedCount,
		TotalBytes:    snap.TotalBytes,
		Message:       summary,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
