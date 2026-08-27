// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package gcc

import (
	"testing"
	"time"

	"github.com/pion/interceptor/internal/cc"
	"github.com/pion/logging"
	"github.com/stretchr/testify/assert"
)

// A zero Arrival marks a lost packet.
func acks(arrived, lost int) []cc.Acknowledgment {
	out := make([]cc.Acknowledgment, 0, arrived+lost)
	for i := 0; i < arrived; i++ {
		out = append(out, cc.Acknowledgment{Arrival: time.Now()})
	}
	for i := 0; i < lost; i++ {
		out = append(out, cc.Acknowledgment{})
	}

	return out
}

// A consumer that must react inside one feedback report cannot use AverageLoss,
// which is smoothed on purpose. InstantLoss reports the newest ratio unsmoothed.
func TestLossStatsReportsInstantAndAverageLoss(t *testing.T) {
	e := newLossBasedBWE(1_000_000, logging.NewDefaultLoggerFactory())

	e.updateLossEstimate(acks(2, 0)) // no loss
	e.updateLossEstimate(acks(1, 1)) // 50% loss

	got := e.getEstimate(1_000_000)
	assert.InDelta(t, 0.5, got.InstantLoss, 1e-9, "InstantLoss must be the newest ratio")
	assert.Less(t, got.AverageLoss, got.InstantLoss, "AverageLoss must lag the newest report")
}

func TestInstantLossIsZeroBeforeAnyFeedback(t *testing.T) {
	e := newLossBasedBWE(1_000_000, logging.NewDefaultLoggerFactory())
	assert.Zero(t, e.getEstimate(1_000_000).InstantLoss)
}
