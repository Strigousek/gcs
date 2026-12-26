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
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"slices"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/attribute"
	"github.com/richardwilkes/gcs/v5/model/jio"
)

// The codes of an EditError.
const (
	CodeBadEdit   = "bad_edit"
	CodeBadNumber = "bad_number"
	CodeBadLength = "bad_length"
	CodeBadWeight = "bad_weight"
	CodeBadValue  = "bad_value"
	CodeGone      = "gone"
	CodeReadOnly  = "read_only"
)

// EditError is returned for an edit that can't be made. Field names the field to blame, if any.
type EditError struct {
	Code  string `json:"code"`
	Field string `json:"field,omitempty"`
}

func (e *EditError) Error() string {
	if e.Field == "" {
		return e.Code
	}
	return e.Code + ": " + e.Field
}

// edit is a single change to a character. Op selects which of the other values apply.
type edit struct {
	Value     *string                    `json:"value"`
	Fields    map[string]json.RawMessage `json:"fields"`
	Op        string                     `json:"op"`
	List      string                     `json:"list"`
	ID        string                     `json:"id"`
	Parent    string                     `json:"parent"`
	To        string                     `json:"to"`
	Field     string                     `json:"field"`
	Reason    string                     `json:"reason"`
	Delta     int                        `json:"delta"`
	Container bool                       `json:"container"`
}

// The lists of a sheet.
const (
	listTraits  = "traits"
	listSkills  = "skills"
	listSpells  = "spells"
	listCarried = "carried"
	listOther   = "other"
	listNotes   = "notes"
)

const fieldPoints = "points"

// newCharacter creates a character that has been given only a name, a player and points.
func newCharacter(name, player, points, reason string) (*gurps.Entity, error) {
	amount, code := parseNumber(points, -fxp.MaxBasePoints, fxp.MaxBasePoints)
	if code != "" {
		return nil, &EditError{Code: code, Field: fieldPoints}
	}
	e := gurps.NewEntity()
	techLevel := e.Profile.TechLevel
	e.Profile = gurps.Profile{}
	e.Profile.Name = name
	e.Profile.PlayerName = player
	e.Profile.TechLevel = techLevel
	e.SetPointsRecord([]*gurps.PointsRecord{{When: e.CreatedOn, Points: amount, Reason: reason}})
	e.Recalculate()
	return e, nil
}

// apply makes the change and recalculates the entity. It returns false if that left the entity as it was.
func apply(e *gurps.Entity, change *edit) (changed bool, err error) {
	before := gurps.Hash64(e)
	if err = change.apply(e); err != nil {
		return false, err
	}
	e.Recalculate()
	if err = change.verify(e); err != nil {
		return false, err
	}
	if gurps.Hash64(e) == before {
		return false, nil
	}
	e.ModifiedOn = jio.Now()
	return true, nil
}

// save returns what Entity.Save writes. The entity must have been recalculated.
func save(e *gurps.Entity) ([]byte, error) {
	gurps.AdjustEquipmentUsesForSave(e.CarriedEquipment)
	gurps.AdjustEquipmentUsesForSave(e.OtherEquipment)
	var buffer bytes.Buffer
	if err := jio.MarshalWrite(&buffer, e, jsontext.WithIndent("\t"), jsonv2.Deterministic(true)); err != nil {
		return nil, err
	}
	buffer.WriteByte('\n')
	return buffer.Bytes(), nil
}

func (c *edit) apply(e *gurps.Entity) error {
	switch c.Op {
	case "pool":
		return c.setPool(e)
	case "attribute":
		return c.setAttribute(e)
	case "profile":
		return setFields(profileFields(e), c.Fields)
	case "points":
		return c.addPoints(e)
	}
	switch c.List {
	case listTraits:
		return applyToList(c, traitList(e), nil)
	case listSkills:
		return applyToList(c, skillList(e), nil)
	case listSpells:
		return applyToList(c, spellList(e), nil)
	case listCarried:
		return applyToList(c, equipmentList(e, true), equipmentList(e, false))
	case listOther:
		return applyToList(c, equipmentList(e, false), equipmentList(e, true))
	case listNotes:
		return applyToList(c, noteList(e), nil)
	default:
		return &EditError{Code: CodeBadEdit}
	}
}

// verify reports a text that is meant to resolve to a number, but does not, in the item the edit set it in.
func (c *edit) verify(e *gurps.Entity) error {
	_, hasValue := c.Fields["value"]
	_, hasWeight := c.Fields["weight"]
	if c.Op == "profile" || (!hasValue && !hasWeight) {
		return nil
	}
	list := equipmentList(e, c.List == listCarried).get()
	var eqp *gurps.Equipment
	if c.Op == "add" {
		if c.Parent != "" {
			list = find(list, c.Parent).Children
		}
		eqp = list[len(list)-1]
	} else {
		eqp = find(list, c.ID)
	}
	if hasValue && eqp.BaseValueScriptError() != "" {
		return &EditError{Code: CodeBadValue, Field: "value"}
	}
	if hasWeight && eqp.BaseWeightScriptError() != "" {
		return &EditError{Code: CodeBadWeight, Field: "weight"}
	}
	return nil
}

func (c *edit) attribute(e *gurps.Entity) (*gurps.Attribute, *gurps.AttributeDef, error) {
	attr, ok := e.Attributes.Set[c.ID]
	if !ok {
		return nil, nil, &EditError{Code: CodeGone}
	}
	def := attr.AttributeDef()
	if def == nil || def.IsSeparator() {
		return nil, nil, &EditError{Code: CodeGone}
	}
	return attr, def, nil
}

func (c *edit) number() (fxp.Int, error) {
	if c.Value == nil {
		return 0, &EditError{Code: CodeBadEdit}
	}
	value, code := parseNumber(*c.Value, -fxp.MaxBasePoints, fxp.MaxBasePoints)
	if code != "" {
		return 0, &EditError{Code: code}
	}
	return value, nil
}

func (c *edit) setPool(e *gurps.Entity) error {
	attr, def, err := c.attribute(e)
	if err != nil {
		return err
	}
	if !isPool(def) {
		return &EditError{Code: CodeBadEdit}
	}
	maximum := attr.Maximum()
	value := attr.Current() + clampDelta(c.Delta)
	if c.Value != nil {
		if value, err = c.number(); err != nil {
			return err
		}
		if (def.Increasing && value < maximum) || (!def.Increasing && value > maximum) {
			return &EditError{Code: CodeBadNumber}
		}
	}
	if !def.AllowsDecimal() {
		value = value.Floor()
	}
	if def.Increasing {
		attr.Damage = (value - maximum).Max(0)
	} else {
		attr.Damage = (maximum - value).Max(0)
	}
	return nil
}

func (c *edit) setAttribute(e *gurps.Entity) error {
	attr, def, err := c.attribute(e)
	if err != nil {
		return err
	}
	if !hasOwnValue(def) {
		return &EditError{Code: CodeReadOnly}
	}
	value, err := c.number()
	if err != nil {
		return err
	}
	attr.SetMaximum(value)
	return nil
}

func isPool(def *gurps.AttributeDef) bool {
	return def.Type == attribute.Pool || def.Type == attribute.PoolRef
}

// hasOwnValue returns whether the attribute can be bought up, rather than only be worked out from others.
func hasOwnValue(def *gurps.AttributeDef) bool {
	switch def.Type {
	case attribute.IntegerRef, attribute.DecimalRef, attribute.PoolRef:
		return false
	default:
		return true
	}
}

func (c *edit) addPoints(e *gurps.Entity) error {
	points, err := c.number()
	if err != nil {
		return err
	}
	e.SetPointsRecord(append([]*gurps.PointsRecord{{When: jio.Now(), Points: points, Reason: c.Reason}},
		e.PointsRecord...))
	return nil
}

// clampDelta keeps sums with the delta from overflowing.
func clampDelta(delta int) fxp.Int {
	return fxp.FromInteger(max(min(delta, 1_000_000), -1_000_000))
}

// itemList is one of the lists of a sheet.
type itemList[T gurps.Node[T]] struct {
	get func() []T
	set func(list []T)
	// create creates an item, a container if asked to, that belongs in the parent, if any.
	create func(parent T, container bool) T
	edit   func(item T, fields map[string]json.RawMessage) error
	// adjust adds the delta to the field, and returns false if the item has no such field.
	adjust func(item T, field string, delta int) bool
	// received is called for an item, once it is in the list, that came from another one.
	received func(item T)
}

func traitList(e *gurps.Entity) *itemList[*gurps.Trait] {
	return &itemList[*gurps.Trait]{
		get: e.TraitList,
		set: e.SetTraitList,
		create: func(parent *gurps.Trait, container bool) *gurps.Trait {
			return gurps.NewTrait(e, parent, container)
		},
		edit: func(t *gurps.Trait, fields map[string]json.RawMessage) error {
			var data gurps.TraitEditData
			data.CopyFrom(t)
			if err := setFields(traitFields(t, &data), fields); err != nil {
				return err
			}
			data.ApplyTo(t)
			return nil
		},
		adjust: func(t *gurps.Trait, field string, delta int) bool {
			if field != "levels" || !t.IsLeveled() {
				return false
			}
			t.Levels = step(t.Levels, delta)
			return true
		},
	}
}

func skillList(e *gurps.Entity) *itemList[*gurps.Skill] {
	return &itemList[*gurps.Skill]{
		get: e.SkillList,
		set: e.SetSkillList,
		create: func(parent *gurps.Skill, container bool) *gurps.Skill {
			return gurps.NewSkill(e, parent, container)
		},
		edit: func(s *gurps.Skill, fields map[string]json.RawMessage) error {
			var data gurps.SkillEditData
			data.CopyFrom(s)
			if err := setFields(skillFields(s, &data), fields); err != nil {
				return err
			}
			data.ApplyTo(s)
			return nil
		},
		adjust: func(s *gurps.Skill, field string, delta int) bool { return adjustPoints(s, field, delta) },
	}
}

func spellList(e *gurps.Entity) *itemList[*gurps.Spell] {
	return &itemList[*gurps.Spell]{
		get: e.SpellList,
		set: e.SetSpellList,
		create: func(parent *gurps.Spell, container bool) *gurps.Spell {
			return gurps.NewSpell(e, parent, container)
		},
		edit: func(s *gurps.Spell, fields map[string]json.RawMessage) error {
			var data gurps.SpellEditData
			data.CopyFrom(s)
			if err := setFields(spellFields(s, &data), fields); err != nil {
				return err
			}
			data.ApplyTo(s)
			return nil
		},
		adjust: func(s *gurps.Spell, field string, delta int) bool { return adjustPoints(s, field, delta) },
	}
}

func adjustPoints(item gurps.RawPointsAdjuster, field string, delta int) bool {
	if field != fieldPoints || item.Container() {
		return false
	}
	item.SetRawPoints(step(item.RawPoints(), delta))
	return true
}

func equipmentList(e *gurps.Entity, carried bool) *itemList[*gurps.Equipment] {
	list := &itemList[*gurps.Equipment]{
		get: e.OtherEquipmentList,
		set: e.SetOtherEquipmentList,
		create: func(parent *gurps.Equipment, container bool) *gurps.Equipment {
			return gurps.NewEquipment(e, parent, container)
		},
		edit: func(eqp *gurps.Equipment, fields map[string]json.RawMessage) error {
			var data gurps.EquipmentEditData
			data.CopyFrom(eqp)
			if err := setFields(equipmentFields(eqp, &data, carried), fields); err != nil {
				return err
			}
			data.ApplyTo(eqp)
			return nil
		},
		adjust: func(eqp *gurps.Equipment, field string, delta int) bool {
			switch {
			case eqp.IsGroup():
				return false
			case field == "quantity":
				eqp.Quantity = step(eqp.Quantity, delta)
			case field == "uses":
				uses := eqp.ResolvedUses() + clampDelta(delta).AsInteger[int]()
				eqp.Uses = max(min(uses, eqp.ResolvedMaxUses()), 0)
			default:
				return false
			}
			return true
		},
	}
	if carried {
		list.get = e.CarriedEquipmentList
		list.set = e.SetCarriedEquipmentList
		list.received = func(item *gurps.Equipment) {
			gurps.Traverse(func(one *gurps.Equipment) bool {
				one.Equipped = true
				return false
			}, false, false, item)
		}
	}
	return list
}

func noteList(e *gurps.Entity) *itemList[*gurps.Note] {
	return &itemList[*gurps.Note]{
		get: e.NoteList,
		set: e.SetNoteList,
		create: func(parent *gurps.Note, container bool) *gurps.Note {
			return gurps.NewNote(e, parent, container)
		},
		edit: func(n *gurps.Note, fields map[string]json.RawMessage) error {
			var data gurps.NoteEditData
			data.CopyFrom(n)
			if err := setFields(noteFields(&data), fields); err != nil {
				return err
			}
			data.ApplyTo(n)
			return nil
		},
	}
}

// step changes a value by whole steps, of which the first one down from a fraction only drops the fraction.
func step(value fxp.Int, delta int) fxp.Int {
	whole := value.Floor()
	if delta < 0 && whole != value {
		delta++
	}
	return max(min(whole+clampDelta(delta), max(fxp.MaxBasePoints, whole)), 0)
}

func applyToList[T gurps.Node[T]](c *edit, list, other *itemList[T]) error {
	var none T
	if c.Op == "add" {
		parent, err := findContainer(list.get(), c.Parent)
		if err != nil {
			return err
		}
		item := list.create(parent, c.Container)
		if err = list.edit(item, c.Fields); err != nil {
			return err
		}
		list.setSiblings(parent, append(list.siblings(parent), item))
		return nil
	}
	item := find(list.get(), c.ID)
	if item == none {
		return &EditError{Code: CodeGone}
	}
	if gurps.IsGranted(item) {
		return &EditError{Code: CodeReadOnly}
	}
	switch c.Op {
	case "edit":
		return list.edit(item, c.Fields)
	case "adjust":
		if list.adjust == nil || !list.adjust(item, c.Field, c.Delta) {
			return &EditError{Code: CodeBadEdit, Field: c.Field}
		}
		return nil
	case "delete":
		// As on the desktop, items a grant gives stay, since they go only with their grant.
		var granted []T
		gurps.Traverse(func(one T) bool {
			if gurps.IsGranted(one) {
				granted = append(granted, one)
			}
			return false
		}, false, false, item.NodeChildren()...)
		list.replace(item, granted...)
		return nil
	case "shift":
		siblings := slices.Clone(list.siblings(item.Parent()))
		from := slices.Index(siblings, item)
		to := from + max(min(c.Delta, len(siblings)), -len(siblings))
		siblings = slices.Delete(siblings, from, from+1)
		siblings = slices.Insert(siblings, max(min(to, len(siblings)), 0), item)
		list.setSiblings(item.Parent(), siblings)
		return nil
	case "move":
		return move(c, item, list, other)
	default:
		return &EditError{Code: CodeBadEdit}
	}
}

func move[T gurps.Node[T]](c *edit, item T, from, other *itemList[T]) error {
	to := from
	if c.To != "" && c.To != c.List {
		if other == nil || (c.To != listCarried && c.To != listOther) {
			return &EditError{Code: CodeBadEdit}
		}
		to = other
	}
	parent, err := findContainer(to.get(), c.Parent)
	if err != nil {
		return err
	}
	var none T
	for one := parent; one != none; one = one.Parent() {
		if one == item {
			return &EditError{Code: CodeBadEdit}
		}
	}
	from.replace(item)
	item.SetParent(parent)
	to.setSiblings(parent, append(to.siblings(parent), item))
	if to != from && to.received != nil {
		to.received(item)
	}
	return nil
}

// replace puts the replacements, if any, in the item's place.
func (l *itemList[T]) replace(item T, replacements ...T) {
	parent := item.Parent()
	for _, one := range replacements {
		one.SetParent(parent)
	}
	siblings := slices.Clone(l.siblings(parent))
	i := slices.Index(siblings, item)
	l.setSiblings(parent, slices.Replace(siblings, i, i+1, replacements...))
}

func (l *itemList[T]) siblings(parent T) []T {
	var none T
	if parent == none {
		return l.get()
	}
	return parent.NodeChildren()
}

func (l *itemList[T]) setSiblings(parent T, siblings []T) {
	var none T
	if parent == none {
		l.set(siblings)
	} else {
		parent.SetChildren(siblings)
	}
}

func find[T gurps.Node[T]](list []T, id string) T {
	var found T
	gurps.Traverse(func(one T) bool {
		if string(one.ID()) != id {
			return false
		}
		found = one
		return true
	}, false, false, list...)
	return found
}

// findContainer returns the container with the ID, or none if the ID is empty.
func findContainer[T gurps.Node[T]](list []T, id string) (T, error) {
	var none T
	if id == "" {
		return none, nil
	}
	parent := find(list, id)
	if parent == none {
		return none, &EditError{Code: CodeGone}
	}
	if !parent.Container() || gurps.IsGranted(parent) {
		return none, &EditError{Code: CodeBadEdit}
	}
	return parent, nil
}
