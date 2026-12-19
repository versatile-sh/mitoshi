package server

func (r Retention) withDefaults(legacy RetentionConfig) Retention {
	return r.WithDefaults(legacy.Analyses, legacy.Samples)
}
