// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motiongate

import (
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/motion"
)

// Selftest proves the comparison still tells drift from a match: an
// animation that plays its token exactly must pass, and one 100 ms slower
// on a different curve must fail.
func Selftest() *gate.Selftest {
	tok := motion.Transition{Duration: 200, Delay: 0, Curve: [4]float64{0.2, 0, 0, 1}}
	same := drift(animation(200, "cubic-bezier(0.2, 0, 0, 1)"), easing("cubic-bezier(0.2, 0, 0, 1)"), tok)
	slow := drift(animation(300, "ease-in"), easing("ease-in"), tok)
	st := &gate.Selftest{}
	if len(over(same, TimeTolerance, TimeTolerance, CurveTolerance)) == 0 {
		st.Ignored++
	}
	if len(over(slow, TimeTolerance, TimeTolerance, CurveTolerance)) == 2 {
		st.Flagged++
	}
	st.OK = st.Ignored == 1 && st.Flagged == 1
	return st
}

func animation(duration float64, e string) motion.Animation {
	delay := 0.0
	return motion.Animation{Target: "selftest", Duration: &duration, Delay: &delay, Easing: e}
}

func easing(s string) motion.Easing {
	e, _ := motion.ParseEasing(s) // fixed, valid easings
	return e
}
