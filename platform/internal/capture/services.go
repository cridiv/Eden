package capture

import (
	"sort"

	"github.com/cridiv/Eden/shared"
)

func diffServices(before, after map[string]shared.ServiceSpec) []shared.ServiceChange {
	names := unionKeys(before, after)
	changes := make([]shared.ServiceChange, 0, len(names))

	for _, name := range names {
		b, hasBefore := before[name]
		a, hasAfter := after[name]
		switch {
		case !hasBefore && hasAfter:
			spec := a
			changes = append(changes, shared.ServiceChange{Name: name, Action: shared.ServiceAdded, After: &spec})
		case hasBefore && !hasAfter:
			spec := b
			changes = append(changes, shared.ServiceChange{Name: name, Action: shared.ServiceRemoved, Before: &spec})
		case hasBefore && hasAfter && !serviceSpecEqual(b, a):
			bSpec, aSpec := b, a
			changes = append(changes, shared.ServiceChange{Name: name, Action: shared.ServiceUpdated, Before: &bSpec, After: &aSpec})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Name < changes[j].Name })
	return changes
}

func serviceSpecEqual(a, b shared.ServiceSpec) bool {
	if a.Name != b.Name || a.Start != b.Start {
		return false
	}
	if a.Port == nil && b.Port == nil {
		return true
	}
	if a.Port == nil || b.Port == nil {
		return false
	}
	return *a.Port == *b.Port
}
