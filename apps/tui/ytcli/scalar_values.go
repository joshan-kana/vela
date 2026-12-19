package ytcli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// YouTrack accepts a human-readable period presentation when updating a
// period field. Minutes are returned by the API but are read-only for writes.
func periodPresentation(minutes int64) string {
	var parts []string
	if hours := minutes / 60; hours != 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if remainder := minutes % 60; remainder != 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%dm", remainder))
	}
	return strings.Join(parts, " ")
}

// CalendarDayUTC returns the UTC timestamp representation used by YouTrack
// date-only fields. Anchoring the calendar day at noon UTC keeps the civil date
// stable across workstation timezone offsets.
func CalendarDayUTC(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
}

// ParseScalarValue converts a typed project-field input into its YouTrack
// request value. Form editors and configured quick actions use the same rules.
func ParseScalarValue(kind, input string) (any, error) {
	original := input
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, nil
	}
	switch kind {
	case "date":
		date, err := time.Parse("2006-01-02", input)
		if err != nil {
			return nil, fmt.Errorf("enter a date like 2026-12-13")
		}
		return CalendarDayUTC(date).UnixMilli(), nil
	case "integer":
		n, err := strconv.ParseInt(input, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("enter a whole number")
		}
		return n, nil
	case "float":
		n, err := strconv.ParseFloat(input, 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, fmt.Errorf("enter a finite number")
		}
		return n, nil
	case "date and time":
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04", "2006-01-02"} {
			if date, err := time.ParseInLocation(layout, input, time.Local); err == nil {
				return date.UnixMilli(), nil
			}
		}
		return nil, fmt.Errorf("enter a date/time like 2026-12-13 14:30")
	case "period":
		duration, err := time.ParseDuration(input)
		if err != nil || duration < 0 || duration%time.Minute != 0 {
			return nil, fmt.Errorf("enter a duration such as 1h30m or 45m")
		}
		return map[string]any{"presentation": periodPresentation(int64(duration / time.Minute)), "$type": "PeriodValue"}, nil
	case "text":
		return map[string]string{"text": original}, nil
	case "string":
		return original, nil
	default:
		return nil, fmt.Errorf("unsupported input type %q", kind)
	}
}
