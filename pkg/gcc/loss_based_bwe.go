// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package gcc

import (
	"math"
	"sync"
	"time"

	"github.com/pion/interceptor/internal/cc"
	"github.com/pion/logging"
)

const (
	// constants from
	// https://datatracker.ietf.org/doc/html/draft-ietf-rmcat-gcc-02#section-6

	increaseLossThreshold = 0.02
	increaseTimeThreshold = 200 * time.Millisecond

	// defaultIncreaseFactor and defaultAverageTimeConstant are the draft's
	// values, used when no option overrides them.
	defaultIncreaseFactor      = 1.05
	defaultAverageTimeConstant = 200 * time.Millisecond

	decreaseLossThreshold = 0.1
	decreaseTimeThreshold = 200 * time.Millisecond
)

// LossStats contains internal statistics of the loss based controller.
type LossStats struct {
	TargetBitrate int
	AverageLoss   float64
}

type lossBasedBandwidthEstimator struct {
	lock        sync.Mutex
	maxBitrate  int
	minBitrate  int
	bitrate     int
	averageLoss float64
	// increaseFactor scales the bitrate on each increase. averageTimeConstant is
	// the time constant of the loss-average filter; a value shorter than the
	// feedback interval leaves the average equal to the newest sample.
	increaseFactor      float64
	averageTimeConstant time.Duration
	lastLossUpdate      time.Time
	lastIncrease        time.Time
	lastDecrease        time.Time
	log                 logging.LeveledLogger
}

func newLossBasedBWE(
	initialBitrate int, increaseFactor float64, averageTimeConstant time.Duration,
	loggerFactory logging.LoggerFactory,
) *lossBasedBandwidthEstimator {
	if increaseFactor <= 0 {
		increaseFactor = defaultIncreaseFactor
	}
	if averageTimeConstant <= 0 {
		averageTimeConstant = defaultAverageTimeConstant
	}

	return &lossBasedBandwidthEstimator{
		lock:                sync.Mutex{},
		maxBitrate:          100_000_000, // 100 mbit
		minBitrate:          100_000,     // 100 kbit
		bitrate:             initialBitrate,
		averageLoss:         0,
		increaseFactor:      increaseFactor,
		averageTimeConstant: averageTimeConstant,
		lastLossUpdate:      time.Time{},
		lastIncrease:        time.Time{},
		lastDecrease:        time.Time{},
		log:                 loggerFactory.NewLogger("gcc_loss_controller"),
	}
}

func (e *lossBasedBandwidthEstimator) getEstimate(wantedRate int) LossStats {
	e.lock.Lock()
	defer e.lock.Unlock()

	if e.bitrate <= 0 {
		e.bitrate = clampInt(wantedRate, e.minBitrate, e.maxBitrate)
	}
	e.bitrate = min(wantedRate, e.bitrate)

	return LossStats{
		TargetBitrate: e.bitrate,
		AverageLoss:   e.averageLoss,
	}
}

func (e *lossBasedBandwidthEstimator) updateLossEstimate(results []cc.Acknowledgment) {
	if len(results) == 0 {
		return
	}

	packetsLost := 0
	for _, p := range results {
		if p.Arrival.IsZero() {
			packetsLost++
		}
	}

	e.lock.Lock()
	defer e.lock.Unlock()

	lossRatio := float64(packetsLost) / float64(len(results))
	e.averageLoss = e.average(time.Since(e.lastLossUpdate), e.averageLoss, lossRatio)
	e.lastLossUpdate = time.Now()

	// The increase gate reads the smoothed loss rather than the maximum of
	// smoothed and instantaneous. Taking the maximum lets a single report veto an
	// increase however low the smoothed loss is, which also makes the loss-average
	// time constant unobservable on this path. The decrease gate keeps the
	// minimum, so a lone burst still cannot force a cut.
	increaseLoss := e.averageLoss
	decreaseLoss := math.Min(e.averageLoss, lossRatio)

	if increaseLoss < increaseLossThreshold && time.Since(e.lastIncrease) > increaseTimeThreshold {
		e.log.Infof(
			"loss controller increasing; averageLoss: %v, decreaseLoss: %v, increaseLoss: %v",
			e.averageLoss, decreaseLoss, increaseLoss,
		)
		e.lastIncrease = time.Now()
		e.bitrate = clampInt(int(e.increaseFactor*float64(e.bitrate)), e.minBitrate, e.maxBitrate)
	} else if decreaseLoss > decreaseLossThreshold && time.Since(e.lastDecrease) > decreaseTimeThreshold {
		e.log.Infof(
			"loss controller decreasing; averageLoss: %v, decreaseLoss: %v, increaseLoss: %v",
			e.averageLoss, decreaseLoss, increaseLoss,
		)
		e.lastDecrease = time.Now()
		e.bitrate = clampInt(int(float64(e.bitrate)*(1-0.5*decreaseLoss)), e.minBitrate, e.maxBitrate)
	}
}

func (e *lossBasedBandwidthEstimator) average(delta time.Duration, prev, sample float64) float64 {
	return sample + math.Exp(-float64(delta.Milliseconds())/float64(e.averageTimeConstant.Milliseconds()))*(prev-sample)
}
