package sampler

// NewCollector returns the platform collector; workspace is the directory whose disk is reported as free space.
func NewCollector(workspace string) Collector { return newCollector(workspace) }
