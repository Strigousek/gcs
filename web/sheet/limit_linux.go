// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package sheet

import "golang.org/x/sys/unix"

// limitMemory ends the process if it goes on to use more than limit bytes of memory. A limit of 0 is none.
func limitMemory(limit uint64) error {
	if limit == 0 {
		return nil
	}
	// Unlike RLIMIT_AS, this leaves out the address space Go merely reserves.
	return unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{Cur: limit, Max: limit})
}
