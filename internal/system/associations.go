package system

func associationChanges[T comparable](current, desired []T) (added, removed []T) {
	wanted := make(map[T]bool, len(desired))
	for _, id := range desired {
		wanted[id] = true
	}
	for _, id := range current {
		if !wanted[id] {
			removed = append(removed, id)
		}
		delete(wanted, id)
	}
	for _, id := range desired {
		if wanted[id] {
			added = append(added, id)
			delete(wanted, id)
		}
	}
	return added, removed
}
