// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

//go:build race

package server_test

import "testing"

// TestRace re-runs the tests that involve concurrency; see its counterpart in model/gurps.
func TestRace(t *testing.T) {
	t.Run("ConcurrentRequests", TestConcurrentRequests)
	t.Run("ConcurrentEditsAllCount", TestConcurrentEditsAllCount)
}
