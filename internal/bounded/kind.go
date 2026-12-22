package bounded

// IsList reports whether the next value is an array.
func (j *JSON) IsList() bool { return j.kind() == '[' }
