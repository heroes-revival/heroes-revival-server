package masters

import (
	"fmt"
	"sort"

	"revival/internal/tbl"
)

// DailyReward is one day of the daily login calendar.
type DailyReward struct {
	Day                 int64 // 1 to 30
	Type, Object, Count int64 // the game's reward type numbers (1 card, 2 item, 3 Bits, 4 friend points, 7 premium)
}

// LoadDaily reads one calendar (a group of login_bonus.tbl: id, group, day,
// type, object, count). The game shows 30 days.
func LoadDaily(tables map[string][]byte, group int64) ([]DailyReward, error) {
	raw, ok := tables["login_bonus.tbl"]
	if !ok {
		return nil, fmt.Errorf("login_bonus.tbl is missing from the game files")
	}
	t, err := tbl.Read(raw)
	if err != nil {
		return nil, fmt.Errorf("login_bonus.tbl: %w", err)
	}
	if len(t.Rows) > 0 && t.Stride < 24 {
		return nil, fmt.Errorf("login_bonus.tbl records are %d bytes, smaller than expected", t.Stride)
	}
	var out []DailyReward
	for _, r := range t.Rows {
		if int64(tbl.Int(r, 4)) == group {
			out = append(out, DailyReward{Day: int64(tbl.Int(r, 8)), Type: int64(tbl.Int(r, 12)),
				Object: int64(tbl.Int(r, 16)), Count: int64(tbl.Int(r, 20))})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	if len(out) != 30 {
		return nil, fmt.Errorf("calendar %d has %d days, not 30", group, len(out))
	}
	for i, d := range out {
		if d.Day != int64(i+1) {
			return nil, fmt.Errorf("calendar %d does not list days 1 to 30 once each", group)
		}
	}
	return out, nil
}
