package bundle

import (
	"encoding/json"
	"fmt"
	"sort"
)

// SettingsFile is the game's table of named switches and values. The
// original data has none; the game reads each name with a default when it
// is absent, so every row here is a choice of this server.
const SettingsFile = "const_code_generic.json"

// Setting is one row of the settings table.
type Setting struct {
	ID       int    `json:"id"`
	Category int    `json:"category"`
	Deleted  int    `json:"delete_flg"`
	Name     string `json:"name"`
	Value    string `json:"value"`
}

// GameSettings writes the settings table with these values (name -> value).
// Rows are numbered from 1 in name order, so the same values always give the
// same table.
func GameSettings(values map[string]string) Rule {
	return Rule{
		Name:   "game settings",
		Reason: "The game reads switches such as reminders, purchases and event pages from a settings table the original data lacks. These rows turn off what cannot work offline (purchases, social network popups, the reminder that crashes without its shop item) and turn on what this server supports.",
		Apply: func(t Tables) error {
			if _, ok := t[SettingsFile]; ok {
				return fmt.Errorf("%s is already in the game files", SettingsFile)
			}
			names := make([]string, 0, len(values))
			for k := range values {
				names = append(names, k)
			}
			sort.Strings(names)
			rows := make([]Setting, 0, len(names))
			for i, k := range names {
				rows = append(rows, Setting{ID: i + 1, Name: k, Value: values[k]})
			}
			b, err := json.Marshal(map[string][]Setting{"table": rows})
			if err != nil {
				return err
			}
			t[SettingsFile] = b
			return nil
		},
	}
}
