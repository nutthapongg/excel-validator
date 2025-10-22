// internal/rules/lookup_provider.go
package rules

type setLookup struct{ s map[string]struct{} }

func NewSetLookup(values []string) setLookup {
	m := make(map[string]struct{}, len(values))
	for _, v := range values {
		m[v] = struct{}{}
	}
	return setLookup{s: m}
}

func (sl setLookup) InSet(key string) bool {
	_, ok := sl.s[key]
	return ok
}
