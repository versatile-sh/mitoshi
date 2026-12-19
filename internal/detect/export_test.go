package detect

func UnregisterForTest(id string) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	kept := registry.list[:0]
	for _, d := range registry.list {
		if d.ID() != id {
			kept = append(kept, d)
		}
	}
	registry.list = kept
}
