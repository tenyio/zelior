package system

func associationChanges(current, desired []int64) (added, removed []int64) {
	wanted := make(map[int64]bool, len(desired))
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
