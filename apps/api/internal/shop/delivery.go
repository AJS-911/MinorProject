package shop

import (
	"strconv"
	"time"
)

type DeliveryEstimate struct {
	OrderWithinMinutes int    `json:"order_within_minutes"`
	Earliest           string `json:"earliest"`
	Latest             string `json:"latest"`
	Label              string `json:"label"`
}

func EstimateDelivery(now time.Time) DeliveryEstimate {
	local := now.In(storeZone)
	cutoff := time.Date(local.Year(), local.Month(), local.Day(), dispatchCutoffHour, 0, 0, 0, storeZone)
	if !local.Before(cutoff) {
		cutoff = cutoff.AddDate(0, 0, 1)
	}

	earliest := addDeliveryDays(cutoff, handlingDays+transitDaysMin)
	latest := addDeliveryDays(cutoff, handlingDays+transitDaysMax)
	return DeliveryEstimate{
		OrderWithinMinutes: int(cutoff.Sub(local).Minutes()),
		Earliest:           earliest.Format(time.DateOnly),
		Latest:             latest.Format(time.DateOnly),
		Label:              shortDate(earliest) + " – " + shortDate(latest),
	}
}

func (d DeliveryEstimate) OrderWithin() string {
	hours, minutes := d.OrderWithinMinutes/60, d.OrderWithinMinutes%60
	switch {
	case hours == 0:
		return pluralize(minutes, "minute")
	case minutes == 0:
		return pluralize(hours, "hour")
	default:
		return pluralize(hours, "hour") + " " + pluralize(minutes, "minute")
	}
}

func addDeliveryDays(from time.Time, days int) time.Time {
	day := from
	for added := 0; added < days; {
		day = day.AddDate(0, 0, 1)
		if day.Weekday() != time.Sunday {
			added++
		}
	}
	return day
}

func shortDate(day time.Time) string {
	return day.Format("Mon, 2 Jan")
}

func pluralize(count int, unit string) string {
	text := strconv.Itoa(count) + " " + unit
	if count != 1 {
		text += "s"
	}
	return text
}
