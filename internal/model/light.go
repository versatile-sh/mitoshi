package model

// LightEngine is the Analysis.Engine of a view built from a run and its jobs alone.
const LightEngine = "mitoshi/light"

// Unread reports that no detector looked at the run: empty findings then mean "not available", never "none".
func (a Analysis) Unread() bool { return a.Engine == LightEngine }
