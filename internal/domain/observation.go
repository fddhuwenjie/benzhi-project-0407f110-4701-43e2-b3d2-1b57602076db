package domain

import "time"

func (c *Case) nextObservationOrdinal() int {
	latest := c.LatestWindows()
	if c.Plan == nil {
		return 0
	}
	for ordinal := 1; ordinal <= c.Plan.RequiredWindows; ordinal++ {
		window, ok := latest[ordinal]
		if !ok || window.Outcome != "passed" {
			return ordinal
		}
	}
	return c.Plan.RequiredWindows + 1
}

func (c *Case) RecordObservation(w ObservationWindow, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusObserving); err != nil {
		return Event{}, err
	}
	if w.WindowID == "" || actor == "" {
		return Event{}, invalid("required", "window_id", "窗口标识和监测人不能为空")
	}
	for _, existing := range c.Windows {
		if existing.WindowID == w.WindowID {
			return Event{}, invalid("duplicate_window_id", "window_id", "替换观察必须使用新的 window_id")
		}
	}
	expected := c.nextObservationOrdinal()
	if w.Ordinal != expected {
		return Event{}, invalid("window_sequence", "ordinal", "观察窗口必须按当前未通过的顺序提交")
	}
	if expected > c.Plan.RequiredWindows {
		return Event{}, invalid("window_count", "ordinal", "观察窗口数量已满足方案")
	}
	if w.DueAt.IsZero() || w.ObservedAt.IsZero() {
		return Event{}, invalid("time", "observed_at", "截止和观察时间不能为空")
	}
	if w.ObservedAt.After(now.Add(time.Minute)) {
		return Event{}, invalid("future", "observed_at", "观察时间不能在未来")
	}
	if w.RecurrenceAreaCM2 < 0 {
		return Event{}, invalid("range", "recurrence_area_cm2", "复现面积不能为负")
	}
	if previous, ok := c.LatestWindows()[w.Ordinal]; ok {
		if previous.Outcome != "failed" {
			return Event{}, invalid("window_already_passed", "ordinal", "已通过的观察窗口不能替换")
		}
		w.ReplacesWindowID = previous.WindowID
	}
	w.FailureReasons = []string{}
	if w.ObservedAt.After(w.DueAt) {
		w.FailureReasons = append(w.FailureReasons, "late_observation")
	}
	if w.RecurrenceAreaCM2 > c.Plan.MaxRecurrenceAreaCM2 {
		w.FailureReasons = append(w.FailureReasons, "recurrence_exceeded")
	}
	if w.ActivityResult != "negative" {
		w.FailureReasons = append(w.FailureReasons, "activity_not_negative")
	}
	if w.TemperatureC < c.Plan.MinTemperatureC || w.TemperatureC > c.Plan.MaxTemperatureC {
		w.FailureReasons = append(w.FailureReasons, "temperature_out_of_range")
	}
	if w.HumidityPercent < c.Plan.MinHumidityPercent || w.HumidityPercent > c.Plan.MaxHumidityPercent {
		w.FailureReasons = append(w.FailureReasons, "humidity_out_of_range")
	}
	if len(w.FailureReasons) > 0 {
		w.Outcome = "failed"
		c.Windows = append(c.Windows, w)
		c.Deviations = append(c.Deviations, Deviation{DeviationID: "obs-" + w.WindowID, SourceType: "observation", SourceID: w.WindowID, WindowOrdinal: w.Ordinal, ReasonCode: w.FailureReasons[0], ObservedValue: w.ActivityResult, ResolutionStatus: "open"})
		c.Status = StatusCorrecting
		return c.appendEvent("observation_failed", actor, now, map[string]any{"window_id": w.WindowID, "ordinal": w.Ordinal, "replaces_window_id": w.ReplacesWindowID, "reasons": w.FailureReasons}), nil
	}
	w.Outcome = "passed"
	c.Windows = append(c.Windows, w)
	if c.ObservationsComplete() {
		c.Status = StatusPendingAcceptance
	}
	return c.appendEvent("observation_passed", actor, now, map[string]any{"window_id": w.WindowID, "ordinal": w.Ordinal, "replaces_window_id": w.ReplacesWindowID, "complete": c.Status == StatusPendingAcceptance}), nil
}
