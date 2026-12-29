package routing

const (
	LimitReached Reason = iota + 1
	Unavailable
	ConnectionFailed
	ModelUnavailable
	TimedOut
	Blocked
	AccountRejected
	InvalidRequest
	Refused
)

type (
	Reason int
)

func (r Reason) AllowsFallback() bool {
	switch r {
	case LimitReached, Unavailable, ConnectionFailed, ModelUnavailable, TimedOut, Blocked:
		return true
	default:
		return false
	}
}
