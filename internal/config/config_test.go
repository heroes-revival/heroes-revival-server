package config

import (
	"strings"
	"testing"
)

func TestShippedDefaultsAreValid(t *testing.T) {
	c, err := Parse(Default())
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Port != 18080 || c.Rewards.BitsMultiplier != 1 || c.Location == nil {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestNotesAndTrailingCommasAreAllowed(t *testing.T) {
	c, err := Parse([]byte(`{
	  // a note
	  "server": { "port": 20000, /* another note */ },
	  "rewards": { "bits_multiplier": 2, },
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Port != 20000 || c.Rewards.BitsMultiplier != 2 {
		t.Fatalf("values not read: %+v", c)
	}
	if c.Server.Address != "0.0.0.0" {
		t.Fatal("a setting left out of the file lost its default")
	}
}

func TestSlashesInsideTextAreNotNotes(t *testing.T) {
	c, err := Parse([]byte(`{"folders": {"save": "C://saves/*keep*/x"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Folders.Save != "C://saves/*keep*/x" {
		t.Fatalf("text was changed: %q", c.Folders.Save)
	}
}

func TestMistakesAreExplained(t *testing.T) {
	cases := map[string]string{
		`{"server": {"prot": 1}}`:                                                  "unknown setting",
		`{"economy": {"shop_products": [1]}}`:                                      "has moved",
		`{"server": {"port": 80}}`:                                                 "between 1024 and 65535",
		`{"server": {"port": "18080"}}`:                                            "should be a int",
		`{"rewards": {"exp_multiplier": 50}}`:                                      "between 0.5 and 10",
		`{"time": {"zone": "Mars/Olympus"}}`:                                       "not a known time zone",
		`{"unknown_calls": {"mode": "maybe"}}`:                                     `"answer_empty" or "refuse"`,
		"{\n\n\"server\": {\"port\": 1 2}}":                                        "line 3",
		`{"server": {"address": "my computer"}}`:                                   "IP address",
		`{/* never closed`:                                                         "never closed",
		`{"events": {"quests": [{"quest": 4, "page": 0, "start": "24/12/2026"}]}}`: "date and time like",
		`{"events": {"quests": [{"quest": 4, "page": 0, "start": "2026-12-26 00:00", "end": "2026-12-24 00:00"}]}}`: "end must come after start",
		`{"events": {"quests": [{"quest": 4, "page": 0, "start": "2026-12-26 00:00", "every_year": true}]}}`:        "needs both start and end",
		`{"battles": {"enemies": [{"enemy": 5, "card_chance": -1}]}}`:                                               "card_chance must be from 0",
		`{"battles": {"item_sets": [{"id": 3, "items": []}]}}`:                                                      "1 to 10 items",
		`{"battles": {"first_clear_rewards": [{"area": 2, "rewards": [{"what": "card", "count": 1}]}]}}`:            "for items and cards, a number",
	}
	for input, want := range cases {
		_, err := Parse([]byte(input))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s\n  want an error containing %q, got %v", input, want, err)
		}
	}
}

func TestEventDatesInTheZone(t *testing.T) {
	c, err := Parse([]byte(`{"time": {"zone": "America/Sao_Paulo"}, "events": {"quests": [{"quest": 4, "page": 0},
		{"quest": 9, "page": 20, "start": "2026-12-24 18:00", "end": "2026-12-26 00:00"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	e := c.Events.Quests[1]
	if e.From.UTC().Format("2006-01-02 15:04") != "2026-12-24 21:00" || e.Until.IsZero() || !c.Events.Quests[0].From.IsZero() {
		t.Fatalf("dates are read in time.zone: %v %v", e.From.UTC(), e.Until)
	}
}
