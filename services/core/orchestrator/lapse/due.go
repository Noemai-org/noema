package lapse

import "time"

// NextDue gives the time of the next lapse of an investigation and what it is. Red stub (AMB-05): not built.
func (c Config) NextDue(in Investigation) (time.Time, Action, error) { return time.Time{}, None, nil }
