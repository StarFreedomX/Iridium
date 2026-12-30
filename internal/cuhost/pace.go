package cuhost

import "time"

const (
	// QualityMed and QualityLow are the JPEG quality steps used under congestion.
	QualityMed = 44
	QualityLow = 26

	// SlowWriteDur and VerySlowDur detect blocked writes before or after flush.
	SlowWriteDur = 150 * time.Millisecond
	VerySlowDur  = 320 * time.Millisecond
	FastWriteDur = 110 * time.Millisecond

	// MinSlowBytes and SlowBPS flag low-throughput writes even when brief.
	MinSlowBytes = 12 * 1024
	SlowBPS      = 220 * 1024

	// RecoverMove, RecoverIdle, and RecoverPoll govern sharpness recovery cadence.
	RecoverMove = 550 * time.Millisecond
	RecoverIdle = 450 * time.Millisecond
	RecoverPoll = 200 * time.Millisecond
)

// QualityFor maps a congestion tier (0/1/2) to a JPEG quality bounded by base.
func QualityFor(qTier, base int) int {
	switch {
	case qTier >= 2:
		return min(base, QualityLow)
	case qTier == 1:
		return min(base, QualityMed)
	default:
		return base
	}
}

// ViewerPace tracks write timing, overwrite pressure, quality degradation, and
// optional browser byte-ack overrides for one live preview subscriber.
// Callers must hold their subscriber mutex when calling *Locked methods.
type ViewerPace struct {
	QualityTier           int
	AckTier               int
	AckHold               bool
	AckActive             bool
	AckSuppressUntil      time.Time
	ShownLowQ             bool
	LastCongested         time.Time
	WriteStart            time.Time
	ConsecutiveOverwrites int
	CleanWrites           int
}

func (p *ViewerPace) writeTimingSuppressedLocked(now time.Time) bool {
	return p.AckActive || (!p.AckSuppressUntil.IsZero() && now.Before(p.AckSuppressUntil))
}

func (p *ViewerPace) MarkCongestedLocked(now time.Time, severe bool) {
	if severe {
		p.QualityTier = 2
	} else if p.QualityTier < 2 {
		p.QualityTier++
	}
	p.LastCongested = now
	p.CleanWrites = 0
}

func (p *ViewerPace) BeginWriteLocked(now time.Time) {
	p.WriteStart = now
}

func (p *ViewerPace) EndWriteLocked(now time.Time, wireBytes int) (dur time.Duration) {
	start := p.WriteStart
	p.WriteStart = time.Time{}
	if start.IsZero() {
		return 0
	}
	dur = now.Sub(start)
	p.ReportWriteLocked(now, dur, wireBytes)
	return dur
}

func (p *ViewerPace) CheckActiveWriteLocked(now time.Time) {
	if p.writeTimingSuppressedLocked(now) || p.WriteStart.IsZero() {
		return
	}
	if dur := now.Sub(p.WriteStart); dur > SlowWriteDur {
		p.MarkCongestedLocked(now, dur > VerySlowDur)
	}
}

func (p *ViewerPace) ReportWriteLocked(now time.Time, dur time.Duration, wireBytes int) {
	if wireBytes < 64 || p.writeTimingSuppressedLocked(now) {
		return
	}
	slow := dur > SlowWriteDur || (wireBytes >= MinSlowBytes && dur > 0 && float64(wireBytes)/dur.Seconds() < SlowBPS)
	if slow {
		p.MarkCongestedLocked(now, dur > VerySlowDur)
		return
	}
	if dur <= FastWriteDur && p.QualityTier > 0 {
		p.CleanWrites++
		if p.CleanWrites >= 2 && (p.LastCongested.IsZero() || now.Sub(p.LastCongested) >= RecoverMove) {
			p.QualityTier = 0
			p.CleanWrites = 0
		}
	}
}

func (p *ViewerPace) EffectiveTierLocked(now time.Time) int {
	p.CheckActiveWriteLocked(now)
	return max(p.QualityTier, p.AckTier)
}

func (p *ViewerPace) MarkDeliveredFullLocked(qTier int, hadPending bool) {
	if qTier > 0 {
		p.ShownLowQ = true
	} else if p.QualityTier == 0 && p.AckTier == 0 && !hadPending && p.WriteStart.IsZero() && !p.AckHold {
		p.ShownLowQ = false
		p.CleanWrites = 0
	}
}

// WriteTimingSuppressedLocked reports whether write-duration and overwrite
// congestion heuristics are suppressed by active byte-acks or the initial ack window.
func (p *ViewerPace) WriteTimingSuppressedLocked(now time.Time) bool {
	return p.writeTimingSuppressedLocked(now)
}

func (p *ViewerPace) RecordOverwriteLocked(now time.Time, isFull bool, suppress bool) {
	p.ConsecutiveOverwrites++
	if !suppress && !p.writeTimingSuppressedLocked(now) && (!isFull || p.ConsecutiveOverwrites >= 2) {
		p.MarkCongestedLocked(now, false)
	}
}

func (p *ViewerPace) ResetOverwriteLocked() {
	p.ConsecutiveOverwrites = 0
}

func (p *ViewerPace) SetAckExpectedLocked(suppressUntil time.Time) {
	p.AckSuppressUntil = suppressUntil
}

func (p *ViewerPace) SetAckStateLocked(now time.Time, active bool, tier int, hold bool) {
	p.AckActive = active
	p.AckTier = tier
	p.AckHold = hold
	if tier > 0 {
		p.LastCongested = now
		p.CleanWrites = 0
	}
}

func (p *ViewerPace) ResetForRecoveryLocked() {
	p.ShownLowQ = false
	p.QualityTier = 0
	p.AckTier = 0
	p.AckHold = false
	p.CleanWrites = 0
	p.ConsecutiveOverwrites = 0
}

func (p *ViewerPace) CanRecoverLocked(now time.Time, queueEmpty bool) bool {
	return p.ShownLowQ && queueEmpty && p.WriteStart.IsZero() && !p.AckHold && !p.LastCongested.IsZero() && now.Sub(p.LastCongested) >= RecoverIdle
}
