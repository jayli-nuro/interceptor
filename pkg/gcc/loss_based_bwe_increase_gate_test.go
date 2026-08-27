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

func ackSet(arrived, lost int) []cc.Acknowledgment {
	out := make([]cc.Acknowledgment, 0, arrived+lost)
	for i := 0; i < arrived; i++ {
		out = append(out, cc.Acknowledgment{Arrival: time.Now()})
	}
	for i := 0; i < lost; i++ {
		out = append(out, cc.Acknowledgment{})
	}

	return out
}

// With a time constant long enough to actually smooth, one lossy report must not
// veto an increase while the smoothed loss stays under increaseLossThreshold.
func TestSingleLossyReportDoesNotVetoIncrease(t *testing.T) {
	e := newLossBasedBWE(500_000, 0, 2*time.Second, logging.NewDefaultLoggerFactory())

	for i := 0; i < 5; i++ {
		e.updateLossEstimate(ackSet(100, 0))
		time.Sleep(time.Millisecond)
	}
	before := e.getEstimate(10_000_000).TargetBitrate

	// One report at 10% loss: five times the 2% gate, but a single sample. Over a
	// 210ms gap a 2s constant leaves the smoothed loss near 0.01.
	time.Sleep(210 * time.Millisecond)
	e.updateLossEstimate(ackSet(90, 10))

	assert.Less(t, e.averageLoss, increaseLossThreshold,
		"smoothed loss must still be under the gate")
	assert.Greater(t, e.getEstimate(10_000_000).TargetBitrate, before,
		"a single lossy report must not block the increase")
}
