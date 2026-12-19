package bundle

import "sync"

// Maker builds the bundle for the player's progress. Most of it never
// changes; a few rules (like where a stage by stage event stands) depend on
// the save. The last bundle is kept, so it is built again only when that
// progress changes.
type Maker struct {
	mu    sync.Mutex
	base  Tables
	rules []Rule
	final []Rule
	key   string
	last  *Bundle
}

// NewMaker checks the fixed rules once by building with no extra rule.
// final rules run after the extra rule (for example turning tables into
// another form).
func NewMaker(base Tables, rules []Rule, final ...Rule) (*Maker, error) {
	m := &Maker{base: base, rules: rules, final: final}
	if _, err := m.For("", nil); err != nil {
		return nil, err
	}
	return m, nil
}

// For returns the bundle with an extra rule. key must name what the extra
// rule depends on: the same key gives the same bundle.
func (m *Maker) For(key string, extra *Rule) (*Bundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last != nil && m.key == key {
		return m.last, nil
	}
	rules := append([]Rule(nil), m.rules...)
	if extra != nil {
		rules = append(rules, *extra)
	}
	rules = append(rules, m.final...)
	b, err := Build(m.base, rules)
	if err != nil {
		return nil, err
	}
	m.key, m.last = key, b
	return b, nil
}
