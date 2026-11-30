package scheduler

import (
	"testing"
	"time"
)

func TestScheduleCRUDAndCronValidation(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	next, err := mgr.ValidateCron("0 2 * * *", 3)
	if err != nil {
		t.Fatalf("ValidateCron valid: %v", err)
	}
	if len(next) != 3 {
		t.Fatalf("expected 3 next runs, got %d", len(next))
	}

	if _, err := mgr.ValidateCron("invalid cron", 3); err == nil {
		t.Fatalf("expected error for invalid cron")
	}

	created, err := mgr.CreateSchedule(Schedule{
		Name:              "Nightly Photos",
		Enabled:           true,
		Cron:              "0 2 * * *",
		Paths:             []string{"/photos/camera"},
		UseGlobalSettings: true,
	})
	if err != nil {
		t.Fatalf("CreateSchedule: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("expected non-empty ID")
	}

	list := mgr.ListSchedules()
	if len(list) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(list))
	}

	toggled, err := mgr.ToggleSchedule(created.ID, false)
	if err != nil {
		t.Fatalf("ToggleSchedule: %v", err)
	}
	if toggled.Enabled {
		t.Fatalf("expected schedule to be disabled")
	}

	mgr.AddHistory(RunHistoryEntry{
		Source:        "schedule",
		ScheduleID:    created.ID,
		ScheduleName:  created.Name,
		Paths:         created.Paths,
		StartedAt:     time.Now().Add(-time.Second),
		FinishedAt:    time.Now(),
		DurationMs:    1000,
		Status:        "success",
		TotalFiles:    10,
		UploadedCount: 8,
		SkippedCount:  2,
	})

	if hist := mgr.ListHistory(); len(hist) != 1 || hist[0].UploadedCount != 8 {
		t.Fatalf("unexpected history: %+v", hist)
	}

	// Reload from disk to verify persistence.
	mgr2, err := NewManager(dir, nil, nil, nil)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	if len(mgr2.ListSchedules()) != 1 || len(mgr2.ListHistory()) != 1 {
		t.Fatalf("persistence check failed: schedules=%d history=%d", len(mgr2.ListSchedules()), len(mgr2.ListHistory()))
	}

	if err := mgr2.DeleteSchedule(created.ID); err != nil {
		t.Fatalf("DeleteSchedule: %v", err)
	}
	if len(mgr2.ListSchedules()) != 0 {
		t.Fatalf("expected 0 schedules after delete")
	}
}
