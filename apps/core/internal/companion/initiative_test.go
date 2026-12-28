package companion

import (
	"testing"
	"time"

	"fala/core/internal/store"
)

func defaultPolicy() store.InitiativePolicy {
	return store.InitiativePolicy{
		ID:                 "default",
		ProactiveEnabled:   true,
		Level:              "balanced",
		OwnerAvailability:  "available",
		QuietHoursEnabled:  true,
		QuietHoursStart:    "22:00",
		QuietHoursEnd:      "07:00",
		Timezone:           "Asia/Jakarta",
		MinIntervalMinutes: 60,
		MaxPerDay:          6,
	}
}

func jakartaTime(year int, month time.Month, day, hour, min int) time.Time {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return time.Date(year, month, day, hour, min, 0, 0, loc).UTC()
}

func TestEvaluate_EmergencyStopSuppressesAll(t *testing.T) {
	res := Evaluate(EvaluateInput{
		Policy:              defaultPolicy(),
		EmergencyStopActive: true,
		Priority:            "critical",
		CandidateMessage:    "System alert",
		Now:                 jakartaTime(2026, 12, 26, 10, 0),
	})
	if res.Decision != DecisionSuppress || res.Stage != 1 {
		t.Fatalf("expected stage 1 suppress, got %+v", res)
	}
}

func TestEvaluate_ProactiveDisabledSuppresses(t *testing.T) {
	p := defaultPolicy()
	p.ProactiveEnabled = false
	res := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "high",
		CandidateMessage: "Reminder",
		Now:              jakartaTime(2026, 12, 26, 10, 0),
	})
	if res.Decision != DecisionSuppress || res.Stage != 2 {
		t.Fatalf("expected stage 2 suppress, got %+v", res)
	}
}

func TestEvaluate_UnknownReliabilitySuppressed(t *testing.T) {
	res := Evaluate(EvaluateInput{
		Policy:            defaultPolicy(),
		Priority:          "normal",
		SourceReliability: "unknown",
		CandidateMessage:  "Are you playing a game?",
		Now:               jakartaTime(2026, 12, 26, 14, 0),
	})
	if res.Decision != DecisionSuppress || res.Stage != 4 {
		t.Fatalf("expected stage 4 suppress for unknown reliability, got %+v", res)
	}
}

func TestEvaluate_MuteUntilWindow(t *testing.T) {
	now := jakartaTime(2026, 12, 26, 14, 0)
	until := now.Add(30 * time.Minute)
	p := defaultPolicy()
	p.MuteUntil = &until

	normal := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		CandidateMessage: "Check-in",
		Now:              now,
	})
	if normal.Decision != DecisionSuppress || normal.Stage != 5 {
		t.Fatalf("expected stage 5 suppress for normal during mute, got %+v", normal)
	}

	critical := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "critical",
		CandidateMessage: "Urgent failure",
		Now:              now,
	})
	if critical.Decision != DecisionDefer || critical.Stage != 5 {
		t.Fatalf("expected stage 5 defer for critical during mute, got %+v", critical)
	}
}

func TestEvaluate_DoNotDisturb(t *testing.T) {
	p := defaultPolicy()
	p.OwnerAvailability = "do_not_disturb"

	normal := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "high",
		CandidateMessage: "Quick update",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if normal.Decision != DecisionSuppress || normal.Stage != 6 {
		t.Fatalf("expected stage 6 suppress on DND, got %+v", normal)
	}

	critical := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "critical",
		CandidateMessage: "Critical alert",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if critical.Decision != DecisionDefer || critical.Stage != 6 {
		t.Fatalf("expected stage 6 defer on DND for critical, got %+v", critical)
	}
}

func TestEvaluate_PassiveModeSuppressesLowAndNormal(t *testing.T) {
	p := defaultPolicy()
	p.Level = "passive"

	lowRes := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		CandidateMessage: "Casual check-in",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if lowRes.Decision != DecisionSuppress || lowRes.Stage != 7 {
		t.Fatalf("expected stage 7 suppress in passive mode, got %+v", lowRes)
	}

	highRes := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "high",
		CandidateMessage: "Scheduled deadline in 15m",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if highRes.Decision != DecisionDeliver {
		t.Fatalf("expected high priority to deliver in passive mode, got %+v", highRes)
	}
}

func TestEvaluate_BusyDefersLowAndNormalBalanced(t *testing.T) {
	p := defaultPolicy()
	p.OwnerAvailability = "busy"

	low := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "low",
		CandidateMessage: "Small note",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if low.Decision != DecisionDefer || low.Stage != 8 {
		t.Fatalf("expected stage 8 defer for busy+low, got %+v", low)
	}

	pActive := p
	pActive.Level = "active"
	normalActive := Evaluate(EvaluateInput{
		Policy:           pActive,
		Priority:         "normal",
		CandidateMessage: "Helpful nudge",
		Now:              jakartaTime(2026, 12, 26, 14, 0),
	})
	if normalActive.Decision != DecisionDeliver {
		t.Fatalf("expected active mode + busy + normal to deliver, got %+v", normalActive)
	}
}

func TestEvaluate_OvernightQuietHoursWrap(t *testing.T) {
	p := defaultPolicy() // 22:00 - 07:00 Asia/Jakarta

	// 23:30 WIB -> inside quiet hours
	lateNight := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		CandidateMessage: "Late check-in",
		Now:              jakartaTime(2026, 12, 26, 23, 30),
	})
	if lateNight.Decision != DecisionDefer || lateNight.Stage != 9 {
		t.Fatalf("expected stage 9 defer at 23:30 WIB, got %+v", lateNight)
	}

	// 06:45 WIB -> inside quiet hours after midnight wrap
	earlyMorning := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "high",
		CandidateMessage: "Early morning reminder",
		Now:              jakartaTime(2026, 12, 27, 6, 45),
	})
	if earlyMorning.Decision != DecisionDefer || earlyMorning.Stage != 9 {
		t.Fatalf("expected stage 9 defer at 06:45 WIB, got %+v", earlyMorning)
	}

	// 07:15 WIB -> outside quiet hours -> deliver
	afterQuiet := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		CandidateMessage: "Good morning",
		Now:              jakartaTime(2026, 12, 27, 7, 15),
	})
	if afterQuiet.Decision != DecisionDeliver {
		t.Fatalf("expected deliver at 07:15 WIB, got %+v", afterQuiet)
	}
}

func TestEvaluate_DedupCooldownAndDailyCap(t *testing.T) {
	now := jakartaTime(2026, 12, 26, 15, 0)
	p := defaultPolicy()

	dup := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		DedupKey:         "daily-checkin-2026-12-26",
		DuplicateRecent:  true,
		CandidateMessage: "Duplicate check-in",
		Now:              now,
	})
	if dup.Decision != DecisionSuppress || dup.Stage != 10 {
		t.Fatalf("expected stage 10 suppress for dedup, got %+v", dup)
	}

	lastDelivered := now.Add(-20 * time.Minute)
	cool := Evaluate(EvaluateInput{
		Policy:           p,
		Priority:         "normal",
		LastDeliveredAt:  &lastDelivered,
		CandidateMessage: "Too soon",
		Now:              now,
	})
	if cool.Decision != DecisionDefer || cool.Stage != 11 {
		t.Fatalf("expected stage 11 defer for cooldown, got %+v", cool)
	}

	capHit := Evaluate(EvaluateInput{
		Policy:              p,
		Priority:            "normal",
		DeliveredTodayCount: 6,
		CandidateMessage:    "Cap reached",
		Now:                 now,
	})
	if capHit.Decision != DecisionSuppress || capHit.Stage != 12 {
		t.Fatalf("expected stage 12 suppress for daily cap, got %+v", capHit)
	}

	// Valid delivery
	ok := Evaluate(EvaluateInput{
		Policy:              p,
		Priority:            "normal",
		SourceReliability:   "verified",
		DeliveredTodayCount: 2,
		CandidateMessage:    "Ready to review your milestone?",
		Now:                 now,
	})
	if ok.Decision != DecisionDeliver || ok.Stage != 13 {
		t.Fatalf("expected stage 13 deliver, got %+v", ok)
	}
}
