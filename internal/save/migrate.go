package save

import "fmt"

// migrations upgrades old saves, one version at a time. Entry n turns a
// version n save into version n+1. Never edit an existing step: add a new one
// and bump SchemaVersion. Saves are only ever moved forward.
var migrations = map[int]func(a *Account) error{
	// 1: func(a *Account) error { a.NewField = defaultValue; return nil },
}

func migrate(a *Account) error {
	if a.Schema < 1 {
		return fmt.Errorf("save has no schema version")
	}
	if a.Schema > SchemaVersion {
		return fmt.Errorf("save was made by a newer server (version %d, this server reads up to %d); update the server", a.Schema, SchemaVersion)
	}
	for a.Schema < SchemaVersion {
		step, ok := migrations[a.Schema]
		if !ok {
			return fmt.Errorf("no upgrade from save version %d", a.Schema)
		}
		if err := step(a); err != nil {
			return fmt.Errorf("upgrading save version %d: %w", a.Schema, err)
		}
		a.Schema++
	}
	return nil
}
