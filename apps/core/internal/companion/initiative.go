package companion

import (
	"fmt"
	"strings"
	"time"

	"fala/core/internal/store"
)

const (
	DecisionDeliver  = "deliver"
	DecisionDefer    = "defer"
	DecisionSuppress = "suppress"
)

// EvaluateInput carries all deterministic signals for the 13-stage Adaptive Initiative Engine (§7).
type EvaluateInput struct {
	Policy              store.InitiativePolicy
	EmergencyStopActive bool
	Priority            string // critical | high | normal | low
	DedupKey            string
	CandidateMessage    string
	SourceReliability   string // verified | inferred | unknown | ""
	Now                 time.Time
	DuplicateRecent     bool
	LastDeliveredAt     *time.Time
	DeliveredTodayCount int
}

// EvaluationResult captures the deterministic decision, stage number (1..13), and human-readable reason.
type EvaluationResult struct {
	Decision string `json:"decision"`
	Stage    int    `json:"stage"`
	Reason   string `json:"reason"`
}

// Evaluate executes the deterministic 13-stage Adaptive Initiative Engine pipeline (FALA-CBS-001 §7).
// Stages:
//  1. Emergency stop hard block
//  2. Global proactive toggle check
//  3. Candidate content & priority sanity check
//  4. Source reliability boundary (never fabricate unknown activity)
//  5. Active mute window (mute_until)
//  6. Owner availability: do_not_disturb
//  7. Initiative level: passive mode
//  8. Owner availability: busy mode
//  9. Quiet hours check in configured IANA timezone (handles overnight wrap e.g. 22:00-07:00)
//
// 10. Deduplication check (recent delivered dedup_key)
// 11. Cooldown check (min_interval_minutes since last delivered initiative)
// 12. Daily frequency cap check (max_per_day in configured timezone)
// 13. Final balanced/active delivery authorization
func Evaluate(in EvaluateInput) EvaluationResult {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	priority := strings.ToLower(strings.TrimSpace(in.Priority))
	level := strings.ToLower(strings.TrimSpace(in.Policy.Level))
	availability := strings.ToLower(strings.TrimSpace(in.Policy.OwnerAvailability))
	reliability := strings.ToLower(strings.TrimSpace(in.SourceReliability))

	// Stage 1: Emergency stop hard block (blocks ALL initiative including critical)
	if in.EmergencyStopActive {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    1,
			Reason:   "stage 1: emergency_stop_active is enabled; all proactive initiative is suppressed",
		}
	}

	// Stage 2: Global proactive enabled toggle
	if !in.Policy.ProactiveEnabled {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    2,
			Reason:   "stage 2: proactive initiative is disabled in policy",
		}
	}

	// Stage 3: Priority & message sanity
	if priority != "critical" && priority != "high" && priority != "normal" && priority != "low" {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    3,
			Reason:   "stage 3: unsupported initiative priority",
		}
	}
	if strings.TrimSpace(in.CandidateMessage) == "" {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    3,
			Reason:   "stage 3: candidate_message is empty",
		}
	}

	// Stage 4: Context reliability guardrail (never fabricate or act proactively on 'unknown' source events)
	if reliability == "unknown" && priority != "critical" {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    4,
			Reason:   "stage 4: source context reliability is unknown; Fala must not assume unverified activity",
		}
	}

	// Stage 5: Active mute_until window
	if in.Policy.MuteUntil != nil && now.Before(*in.Policy.MuteUntil) {
		if priority == "critical" {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    5,
				Reason:   "stage 5: mute_until is active; critical initiative deferred until mute window expires",
			}
		}
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    5,
			Reason:   "stage 5: mute_until window is active; ordinary proactive initiative suppressed",
		}
	}

	// Stage 6: Owner availability = do_not_disturb
	if availability == "do_not_disturb" {
		if priority == "critical" {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    6,
				Reason:   "stage 6: owner_availability is do_not_disturb; critical notice deferred rather than interrupting silently",
			}
		}
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    6,
			Reason:   "stage 6: owner_availability is do_not_disturb; proactive interaction suppressed",
		}
	}

	// Stage 7: Initiative level = passive
	if level == "passive" && (priority == "low" || priority == "normal") {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    7,
			Reason:   "stage 7: initiative level is passive; unsolicited low/normal conversation suppressed",
		}
	}

	// Stage 8: Owner availability = busy
	if availability == "busy" {
		if priority == "low" {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    8,
				Reason:   "stage 8: owner_availability is busy; low-priority initiative deferred",
			}
		}
		if priority == "normal" && level != "active" {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    8,
				Reason:   "stage 8: owner_availability is busy in balanced mode; normal-priority initiative deferred",
			}
		}
	}

	// Stage 9: Quiet hours in configured IANA timezone (supports overnight wrap e.g. 22:00-07:00)
	if in.Policy.QuietHoursEnabled && priority != "critical" {
		if inQuiet, tzErr := IsWithinQuietHours(now, in.Policy.QuietHoursStart, in.Policy.QuietHoursEnd, in.Policy.Timezone); tzErr == nil && inQuiet {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    9,
				Reason:   fmt.Sprintf("stage 9: quiet hours active (%s-%s %s); initiative deferred", in.Policy.QuietHoursStart, in.Policy.QuietHoursEnd, in.Policy.Timezone),
			}
		}
	}

	// Stage 10: Deduplication key check
	if strings.TrimSpace(in.DedupKey) != "" && in.DuplicateRecent {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    10,
			Reason:   "stage 10: duplicate dedup_key already delivered recently; suppressed",
		}
	}

	// Stage 11: Cooldown interval (min_interval_minutes)
	if in.Policy.MinIntervalMinutes > 0 && in.LastDeliveredAt != nil && priority != "critical" {
		minGap := time.Duration(in.Policy.MinIntervalMinutes) * time.Minute
		elapsed := now.Sub(*in.LastDeliveredAt)
		if elapsed >= 0 && elapsed < minGap {
			return EvaluationResult{
				Decision: DecisionDefer,
				Stage:    11,
				Reason:   fmt.Sprintf("stage 11: cooldown active (%d min required between proactive initiatives); deferred", in.Policy.MinIntervalMinutes),
			}
		}
	}

	// Stage 12: Daily frequency cap (max_per_day)
	if in.Policy.MaxPerDay > 0 && in.DeliveredTodayCount >= int(in.Policy.MaxPerDay) && priority != "critical" {
		return EvaluationResult{
			Decision: DecisionSuppress,
			Stage:    12,
			Reason:   fmt.Sprintf("stage 12: daily initiative cap reached (%d/%d); suppressed", in.DeliveredTodayCount, in.Policy.MaxPerDay),
		}
	}

	// Stage 13: Final balanced/active sensitivity check & delivery approval
	if level == "balanced" && priority == "low" && reliability == "inferred" {
		return EvaluationResult{
			Decision: DecisionDefer,
			Stage:    13,
			Reason:   "stage 13: balanced mode defers low-priority inferred initiatives to avoid over-messaging",
		}
	}

	return EvaluationResult{
		Decision: DecisionDeliver,
		Stage:    13,
		Reason:   fmt.Sprintf("stage 13: approved for delivery (level=%s, availability=%s, priority=%s)", level, availability, priority),
	}
}

// StartOfDayInTimezone computes the start of the current local day in the given IANA timezone, returned in UTC.
func StartOfDayInTimezone(now time.Time, tzName string) time.Time {
	loc := loadLocationOrUTC(tzName)
	local := now.In(loc)
	startLocal := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return startLocal.UTC()
}

// IsWithinQuietHours evaluates whether `now` falls inside [startHHMM, endHHMM) in the given IANA timezone,
// accurately handling overnight wrap ranges such as 22:00-07:00.
func IsWithinQuietHours(now time.Time, startHHMM, endHHMM, tzName string) (bool, error) {
	startMin, err := parseHHMM(startHHMM)
	if err != nil {
		return false, err
	}
	endMin, err := parseHHMM(endHHMM)
	if err != nil {
		return false, err
	}
	if startMin == endMin {
		return false, nil
	}

	loc := loadLocationOrUTC(tzName)
	local := now.In(loc)
	curMin := local.Hour()*60 + local.Minute()

	if startMin < endMin {
		// Same-day range, e.g. 13:00-15:00
		return curMin >= startMin && curMin < endMin, nil
	}
	// Overnight wrap range, e.g. 22:00-07:00
	return curMin >= startMin || curMin < endMin, nil
}

// ValidateHHMM validates a 24-hour HH:MM string.
func ValidateHHMM(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if _, err := parseHHMM(cleaned); err != nil {
		return "", err
	}
	return cleaned, nil
}

// ValidateTimezone validates an IANA timezone name.
func ValidateTimezone(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", fmt.Errorf("timezone is required")
	}
	if _, err := time.LoadLocation(cleaned); err != nil {
		return "", fmt.Errorf("invalid IANA timezone: %s", cleaned)
	}
	return cleaned, nil
}

func parseHHMM(raw string) (int, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("time must use HH:MM format")
	}
	var h, m int
	if _, err := fmt.Sscanf(parts[0], "%d", &h); err != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("hour must be between 00 and 23")
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &m); err != nil || m < 0 || m > 59 {
		return 0, fmt.Errorf("minute must be between 00 and 59")
	}
	return h*60 + m, nil
}

func loadLocationOrUTC(tzName string) *time.Location {
	loc, err := time.LoadLocation(strings.TrimSpace(tzName))
	if err != nil {
		return time.UTC
	}
	return loc
}
