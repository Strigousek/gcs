// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package sheet

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"slices"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/jio"
)

// Loot is kept as a character file of which only the other equipment, the notes and some of the profile are used, so
// that it can be edited just as a character is: Profile.Title is the location and Profile.Organization the session.

// Transfer moves equipment from one character or loot to another.
type Transfer struct {
	List     string `json:"list"` // Of what it is taken from
	ID       string `json:"id"`
	Quantity string `json:"quantity"` // All of it if empty
	// ToLoot puts it with the other equipment rather than the carried.
	ToLoot bool `json:"toLoot"`
}

// transferFiles holds the files of both sides of a transfer.
type transferFiles struct {
	From []byte `json:"from"`
	To   []byte `json:"to"`
}

// Transfer returns the files of both sides after the transfer. It fails as Edit does.
func (e *Engine) Transfer(ctx context.Context, from, to []byte, transfer *Transfer) (newFrom, newTo []byte, err error) {
	head, err := json.Marshal(transfer)
	if err != nil {
		return nil, nil, err
	}
	body, err := json.Marshal(&transferFiles{From: from, To: to})
	if err != nil {
		return nil, nil, err
	}
	reply, err := e.request(ctx, &message{kind: requestTransfer, head: head, body: body})
	if err != nil {
		return nil, nil, err
	}
	var files transferFiles
	err = json.Unmarshal(reply.body, &files)
	return files.From, files.To, err
}

// ImportLoot returns a loot file of the desktop application the way loot is kept here. It fails as Load does.
func (e *Engine) ImportLoot(ctx context.Context, data []byte) (*Sheet, []byte, error) {
	return e.exchange(ctx, &message{kind: requestImportLoot, body: data})
}

// ExportLoot returns the loot in data as a loot file of the desktop application.
func (e *Engine) ExportLoot(ctx context.Context, data []byte) ([]byte, error) {
	reply, err := e.request(ctx, &message{kind: requestExportLoot, body: data})
	if err != nil {
		return nil, err
	}
	return reply.body, nil
}

func (t *Transfer) apply(body []byte) (*message, error) {
	var files transferFiles
	if err := json.Unmarshal(body, &files); err != nil {
		return nil, err
	}
	from, err := parse(files.From)
	if err != nil {
		return nil, err
	}
	to, err := parse(files.To)
	if err != nil {
		return nil, err
	}
	if err = t.move(from, to); err != nil {
		return nil, err
	}
	for _, one := range []struct {
		e    *gurps.Entity
		data *[]byte
	}{{from, &files.From}, {to, &files.To}} {
		one.e.Recalculate()
		one.e.ModifiedOn = jio.Now()
		if *one.data, err = save(one.e); err != nil {
			return nil, err
		}
	}
	reply := &message{kind: replyTransfer}
	reply.body, err = json.Marshal(&files)
	return reply, err
}

func (t *Transfer) move(from, to *gurps.Entity) error {
	if t.List != listCarried && t.List != listOther {
		return &EditError{Code: CodeBadEdit}
	}
	source := equipmentList(from, t.List == listCarried)
	item := find(source.get(), t.ID)
	if item == nil {
		return &EditError{Code: CodeGone}
	}
	target := equipmentList(to, !t.ToLoot)
	moved := item.Clone(gurps.LibraryFile{}, to, nil, gurps.Duplicate)
	quantity := item.Quantity
	if t.Quantity != "" && !item.IsGroup() {
		var code string
		if quantity, code = parseNumber(t.Quantity, 0, item.Quantity); code != "" || quantity == 0 {
			return &EditError{Code: CodeBadNumber, Field: fieldQuantity}
		}
	}
	if quantity < item.Quantity && !item.IsGroup() {
		item.Quantity -= quantity
	} else {
		siblings := slices.DeleteFunc(slices.Clone(source.siblings(item.Parent())), func(one *gurps.Equipment) bool { return one == item })
		source.setSiblings(item.Parent(), siblings)
	}
	moved.Quantity = quantity
	gurps.Traverse(func(one *gurps.Equipment) bool {
		one.Equipped = false
		one.SetDisabled(false)
		return false
	}, false, false, moved)
	for _, one := range target.get() {
		if one.MergeMatches(moved) {
			one.Quantity += moved.Quantity
			return nil
		}
	}
	target.set(append(slices.Clone(target.get()), moved))
	return nil
}

func parseLoot(data []byte) (*gurps.Entity, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	header, err := jio.ReadHeader(data)
	if err == nil {
		err = jio.CheckHeader(header, gurps.LootDataKind, jio.MinimumDataVersion)
	}
	var loot gurps.Loot
	if err == nil {
		err = jio.Unmarshal(data, &loot)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	e, err := newCharacter(loot.Name, "", "0", "")
	if err != nil {
		return nil, err
	}
	e.Profile.Title = loot.Location
	e.Profile.Organization = loot.Session
	for _, one := range loot.Equipment {
		e.OtherEquipment = append(e.OtherEquipment, one.Clone(gurps.LibraryFile{}, e, nil, gurps.Copy))
	}
	for _, one := range loot.Notes {
		e.Notes = append(e.Notes, one.Clone(gurps.LibraryFile{}, e, nil, gurps.Copy))
	}
	e.Recalculate()
	return e, nil
}

func lootFile(e *gurps.Entity) ([]byte, error) {
	loot := gurps.NewLoot()
	loot.Name = e.Profile.Name
	loot.Location = e.Profile.Title
	loot.Session = e.Profile.Organization
	loot.ModifiedOn = e.ModifiedOn
	for _, one := range e.OtherEquipment {
		loot.Equipment = append(loot.Equipment, one.Clone(gurps.LibraryFile{}, nil, nil, gurps.Copy))
	}
	for _, one := range e.Notes {
		loot.Notes = append(loot.Notes, one.Clone(gurps.LibraryFile{}, nil, nil, gurps.Copy))
	}
	gurps.AdjustEquipmentUsesForSave(loot.Equipment)
	var buffer bytes.Buffer
	err := jio.MarshalWrite(&buffer, loot, jsontext.WithIndent("\t"), jsonv2.Deterministic(true))
	return buffer.Bytes(), err
}

// handleLoot answers the requests that only concern loot, and returns nil for any other.
func handleLoot(request *message) (*message, error) {
	switch request.kind {
	case requestTransfer:
		var transfer Transfer
		if err := json.Unmarshal(request.head, &transfer); err != nil {
			return nil, err
		}
		return transfer.apply(request.body)
	case requestExportLoot:
		e, err := parse(request.body)
		if err != nil {
			return nil, err
		}
		reply := &message{kind: replyLoot}
		reply.body, err = lootFile(e)
		return reply, err
	default:
		return nil, nil //nolint:nilnil // As documented
	}
}
