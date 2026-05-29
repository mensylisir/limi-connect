package cron

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	robfigcron "github.com/robfig/cron/v3"
)

// nlParser holds regexes for natural-language cron parsing.
type nlParser struct {
	atRe      *regexp.Regexp
	weekdayRe *regexp.Regexp
	hourMinRe *regexp.Regexp
	hourOnlyRe *regexp.Regexp
}

func newNLParser() *nlParser {
	return &nlParser{
		atRe:       regexp.MustCompile(`(?i)\bat\s+`),
		weekdayRe:  regexp.MustCompile(`(?i)\b(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`),
		hourMinRe:  regexp.MustCompile(`(?i)\b(\d{1,2}):(\d{2})\s*(am|pm)?\b`),
		hourOnlyRe: regexp.MustCompile(`(?i)\b(\d{1,2})\s*(am|pm)\b`),
	}
}

// ParseNL converts common English natural-language descriptions into a 5-field cron expression.
// It returns the original string unchanged if it already looks like a cron expression or is unrecognized.
func ParseNL(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))

	// Already a cron expression (contains spaces and digits/slashes/asterisks)
	if isCronExpr(s) {
		return s
	}

	p := newNLParser()

	// Extract time of day: default to midnight if not specified
	hour, min := 0, 0
	foundTime := false

	if m := p.hourMinRe.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		min, _ = strconv.Atoi(m[2])
		if strings.ToLower(m[3]) == "pm" && hour != 12 {
			hour += 12
		}
		if strings.ToLower(m[3]) == "am" && hour == 12 {
			hour = 0
		}
		foundTime = true
	} else if m := p.hourOnlyRe.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		min = 0
		if strings.ToLower(m[2]) == "pm" && hour != 12 {
			hour += 12
		}
		if strings.ToLower(m[2]) == "am" && hour == 12 {
			hour = 0
		}
		foundTime = true
	}

	// Simple frequency-based patterns (no explicit time component defaults to midnight)
	switch {
	case matches(s, "every minute"):
		return "* * * * *"
	case matches(s, "every 5 minutes", "every five minutes"):
		return "*/5 * * * *"
	case matches(s, "every 10 minutes", "every ten minutes"):
		return "*/10 * * * *"
	case matches(s, "every 15 minutes", "every fifteen minutes"):
		return "*/15 * * * *"
	case matches(s, "every 30 minutes", "every thirty minutes"):
		return "*/30 * * * *"
	case matches(s, "every hour", "hourly"):
		return fmt.Sprintf("%d * * * *", min)
	case matches(s, "every day", "daily"):
		return fmt.Sprintf("%d %d * * *", min, hour)
	case matches(s, "every week", "weekly"):
		if !foundTime {
			hour, min = 0, 0
		}
		return fmt.Sprintf("%d %d * * 0", min, hour)
	case matches(s, "every month", "monthly"):
		if !foundTime {
			hour, min = 0, 0
		}
		return fmt.Sprintf("%d %d 1 * *", min, hour)
	}

	// Weekday-specific patterns
	var weekday int = -1
	if m := p.weekdayRe.FindStringSubmatch(s); m != nil {
		weekday = weekdayNum(m[1])
	}

	if weekday >= 0 {
		if matches(s, "every") {
			if !foundTime {
				hour, min = 0, 0
			}
			return fmt.Sprintf("%d %d * * %d", min, hour, weekday)
		}
	}

	// Specific time-of-day without recurrence frequency (defaults to daily)
	if foundTime {
		return fmt.Sprintf("%d %d * * *", min, hour)
	}

	return input
}

func isCronExpr(s string) bool {
	fields := strings.Fields(s)
	if len(fields) >= 5 {
		// If it contains cron-specific chars like *, /, -, it's likely already cron
		for _, f := range fields[:5] {
			if strings.ContainsAny(f, "*/,-?L#") {
				return true
			}
		}
	}
	return false
}

func matches(s string, candidates ...string) bool {
	for _, c := range candidates {
		if strings.Contains(s, c) {
			return true
		}
	}
	return false
}

func weekdayNum(name string) int {
	switch strings.ToLower(name) {
	case "sunday":
		return 0
	case "monday":
		return 1
	case "tuesday":
		return 2
	case "wednesday":
		return 3
	case "thursday":
		return 4
	case "friday":
		return 5
	case "saturday":
		return 6
	}
	return -1
}

// ParseNLWithNow is like ParseNL but returns an error if the expression is invalid.
// It also validates the resulting cron by parsing it with robfig/cron.
func ParseNLWithNow(input string) (string, error) {
	expr := ParseNL(input)
	schedule, err := robfigcron.ParseStandard(expr)
	if err != nil {
		return "", fmt.Errorf("invalid cron expression %q: %w", expr, err)
	}
	_ = schedule.Next(time.Now()) // sanity check
	return expr, nil
}
