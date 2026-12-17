package liveness

import "time"

type State string

const (
	Online  State = "online"
	Stale   State = "stale"
	Offline State = "offline"
)

func Status(lastSeen *time.Time, interval time.Duration, lastStatus string, lastStatusAt *time.Time, now time.Time) (State, time.Duration, time.Duration) {
	staleAfter, offlineAfter := 3*interval, 10*interval
	switch {
	case lastSeen == nil,
		lastStatus == "offline" && lastStatusAt != nil && !lastStatusAt.Before(*lastSeen),
		now.Sub(*lastSeen) >= offlineAfter:
		return Offline, staleAfter, offlineAfter
	case now.Sub(*lastSeen) >= staleAfter:
		return Stale, staleAfter, offlineAfter
	default:
		return Online, staleAfter, offlineAfter
	}
}
