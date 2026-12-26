package triggers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Embed IANA timezone database for slim containers without /usr/share/zoneinfo.
)

// cronHorizonYears bounds the forward search so impossible dates (e.g. Feb 31) fail cleanly while Feb 29 across
// non-leap century boundaries still resolves.
const cronHorizonYears = 8

type cronSpec struct {
	minute  uint64
	hour    uint64
	dom     uint64
	month   uint64
	dow     uint64
	domStar bool
	dowStar bool
}

// NextCron parses a 5-field POSIX cron expression ("min hour dom month dow") and returns the earliest matching
// instant strictly after `after` evaluated in `loc` (returned in UTC).
func NextCron(expr string, loc *time.Location, after time.Time) (time.Time, error) {
	if loc == nil {
		return time.Time{}, errors.New("cron location is required")
	}
	spec, err := parseCron(expr)
	if err != nil {
		return time.Time{}, err
	}
	t := after.UTC().Truncate(time.Minute).Add(time.Minute)
	limit := t.Add(cronHorizonYears * 366 * 24 * time.Hour)
	for !t.After(limit) {
		local := t.In(loc)
		if (spec.month & (uint64(1) << uint(local.Month()))) == 0 {
			next := time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, loc).UTC()
			t = advanceAtLeastMinute(t, next)
			continue
		}
		if !spec.matchDay(local) {
			next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc).UTC()
			t = advanceAtLeastMinute(t, next)
			continue
		}
		if (spec.hour&(uint64(1)<<uint(local.Hour()))) != 0 && (spec.minute&(uint64(1)<<uint(local.Minute()))) != 0 {
			return t, nil
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("cron expression %q matches no date within %d years", expr, cronHorizonYears)
}

func advanceAtLeastMinute(cur, candidate time.Time) time.Time {
	if candidate.After(cur) {
		return candidate
	}
	return cur.Add(time.Minute)
}

func (s cronSpec) matchDay(local time.Time) bool {
	domOK := (s.dom & (uint64(1) << uint(local.Day()))) != 0
	dowOK := (s.dow & (uint64(1) << uint(local.Weekday()))) != 0
	switch {
	case s.domStar && s.dowStar:
		return true
	case s.domStar:
		return dowOK
	case s.dowStar:
		return domOK
	default:
		return domOK || dowOK
	}
}

func parseCron(expr string) (cronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return cronSpec{}, fmt.Errorf("invalid cron expression %q: expected 5 fields (min hour dom month dow)", expr)
	}
	minMask, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return cronSpec{}, fmt.Errorf("invalid cron minute %q: %w", fields[0], err)
	}
	hourMask, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return cronSpec{}, fmt.Errorf("invalid cron hour %q: %w", fields[1], err)
	}
	domMask, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return cronSpec{}, fmt.Errorf("invalid cron day-of-month %q: %w", fields[2], err)
	}
	monthMask, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return cronSpec{}, fmt.Errorf("invalid cron month %q: %w", fields[3], err)
	}
	dowMask, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return cronSpec{}, fmt.Errorf("invalid cron day-of-week %q: %w", fields[4], err)
	}
	if (dowMask & (1 << 7)) != 0 {
		dowMask = (dowMask &^ (1 << 7)) | 1
	}
	return cronSpec{
		minute:  minMask,
		hour:    hourMask,
		dom:     domMask,
		month:   monthMask,
		dow:     dowMask,
		domStar: fields[2] == "*",
		dowStar: fields[4] == "*",
	}, nil
}

func parseCronField(raw string, minVal, maxVal int) (uint64, error) {
	if raw == "" {
		return 0, errors.New("empty field")
	}
	var mask uint64
	for part := range strings.SplitSeq(raw, ",") {
		sub, err := parseCronPart(part, minVal, maxVal)
		if err != nil {
			return 0, err
		}
		mask |= sub
	}
	return mask, nil
}

func parseCronPart(part string, minVal, maxVal int) (uint64, error) {
	if part == "" {
		return 0, errors.New("empty list element")
	}
	base, stepStr, hasStep := strings.Cut(part, "/")
	step := 1
	if hasStep {
		if stepStr == "" || strings.Contains(stepStr, "/") {
			return 0, fmt.Errorf("invalid step in %q", part)
		}
		n, err := strconv.Atoi(stepStr)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid step %q", stepStr)
		}
		step = n
	}
	lo, hi, err := parseCronRange(base, hasStep, minVal, maxVal)
	if err != nil {
		return 0, err
	}
	var mask uint64
	for v := lo; v <= hi; v += step {
		mask |= uint64(1) << uint(v)
	}
	return mask, nil
}

func parseCronRange(base string, hasStep bool, minVal, maxVal int) (lo, hi int, err error) {
	if base == "*" {
		return minVal, maxVal, nil
	}
	if loStr, hiStr, isRange := strings.Cut(base, "-"); isRange {
		return parseCronBounds(base, loStr, hiStr, minVal, maxVal)
	}
	v, err := strconv.Atoi(base)
	if err != nil || v < minVal || v > maxVal {
		return 0, 0, fmt.Errorf("value %q out of bounds %d..%d", base, minVal, maxVal)
	}
	if hasStep {
		return v, maxVal, nil
	}
	return v, v, nil
}

func parseCronBounds(base, loStr, hiStr string, minVal, maxVal int) (lo, hi int, err error) {
	if strings.Contains(hiStr, "-") {
		return 0, 0, fmt.Errorf("invalid range %q", base)
	}
	lo, err = strconv.Atoi(loStr)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid range start %q", loStr)
	}
	hi, err = strconv.Atoi(hiStr)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid range end %q", hiStr)
	}
	if lo < minVal || hi > maxVal || lo > hi {
		return 0, 0, fmt.Errorf("range %d-%d out of bounds %d..%d", lo, hi, minVal, maxVal)
	}
	return lo, hi, nil
}
