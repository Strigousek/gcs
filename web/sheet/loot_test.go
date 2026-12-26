// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package sheet_test

import (
	"testing"

	"github.com/richardwilkes/gcs/v5/web/sheet"
)

func TestTransfer(t *testing.T) {
	g := newGame(t)
	move := func(from, to []byte, transfer *sheet.Transfer) (newFrom, newTo []byte, after *sheet.Sheet) {
		newFrom, newTo, err := g.engine.Transfer(t.Context(), from, to, transfer)
		g.c.NoError(err)
		after, err = g.engine.Load(t.Context(), newTo)
		g.c.NoError(err)
		return newFrom, newTo, after
	}
	_, empty, err := g.engine.New(t.Context(), "Loot", "", "0", "")
	g.c.NoError(err)

	// Part of a stack in a container, and then more of it, which joins the first.
	from, loot, after := move(g.data, empty, &sheet.Transfer{List: "carried", ID: g.ids["Arrows"], Quantity: "5", ToLoot: true})
	g.c.Equal("5", after.Other[0].Quantity)
	from, loot, after = move(from, loot, &sheet.Transfer{List: "carried", ID: g.ids["Arrows"], Quantity: "3", ToLoot: true})
	g.c.Equal(1, len(after.Other))
	g.c.Equal("8", after.Other[0].Quantity)

	// The container with the rest
	from, loot, after = move(from, loot, &sheet.Transfer{List: "carried", ID: g.ids["Bag"], ToLoot: true})
	g.c.Equal(3, len(after.Other))
	g.c.Equal("12", after.Other[2].Quantity)
	left, err := g.engine.Load(t.Context(), from)
	g.c.NoError(err)
	g.c.Equal(0, len(left.Carried))

	_, _, after = move(loot, from, &sheet.Transfer{List: "other", ID: string(after.Other[1].ID)})
	g.c.Equal(2, len(after.Carried))

	for _, one := range []*sheet.Transfer{
		{List: "other", ID: "x"},
		{List: "traits", ID: g.ids["Luck"]},
		{List: "other", ID: g.ids["Horse"], Quantity: "2"},
		{List: "other", ID: g.ids["Horse"], Quantity: "0"},
	} {
		_, _, err = g.engine.Transfer(t.Context(), g.data, empty, one)
		g.c.HasError(err)
	}
}
