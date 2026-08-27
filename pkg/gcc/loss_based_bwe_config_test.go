// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package gcc

import (
	"testing"
	"time"

	"github.com/pion/logging"
	"github.com/stretchr/testify/assert"
)

func TestLossBasedBWEUsesDraftDefaults(t *testing.T) {
	e := newLossBasedBWE(500_000, 0, 0, logging.NewDefaultLoggerFactory())
	assert.InDelta(t, defaultIncreaseFactor, e.increaseFactor, 1e-9)
	assert.Equal(t, defaultAverageTimeConstant, e.averageTimeConstant)
}

func TestLossBasedBWEHonoursConfiguredValues(t *testing.T) {
	e := newLossBasedBWE(500_000, 1.15, 2*time.Second, logging.NewDefaultLoggerFactory())
	assert.InDelta(t, 1.15, e.increaseFactor, 1e-9)
	assert.Equal(t, 2*time.Second, e.averageTimeConstant)
}

// A time constant shorter than the feedback interval leaves the average equal to
// the newest sample, which is what makes it configurable worthwhile.
func TestLossAverageTimeConstantControlsSmoothing(t *testing.T) {
	const feedbackInterval = 700 * time.Millisecond
	factory := logging.NewDefaultLoggerFactory()

	short := newLossBasedBWE(500_000, 0, defaultAverageTimeConstant, factory)
	long := newLossBasedBWE(500_000, 0, 2*time.Second, factory)

	// Previous average 0, newest sample 0.5.
	gotShort := short.average(feedbackInterval, 0, 0.5)
	gotLong := long.average(feedbackInterval, 0, 0.5)

	// exp(-700/200) = 0.03, so the 200ms filter is 97% the newest sample.
	assert.InDelta(t, 0.5, gotShort, 0.02, "a 200ms constant tracks the newest sample")
	// exp(-700/2000) = 0.70, so 70% of the previous average survives.
	assert.InDelta(t, 0.148, gotLong, 0.01, "a 2s constant retains most of the history")
	assert.Less(t, gotLong, gotShort, "a longer constant must smooth more")
}
