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
	"encoding/base64"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"image"
	"io/fs"
	"log/slog"
	"regexp"
	"slices"

	// The kinds of portraits.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
)

// The lists the library puts modifiers in, which belong to a trait or a piece of equipment rather than on the sheet.
const (
	listTraitModifiers     = "traitModifiers"
	listEquipmentModifiers = "equipmentModifiers"
)

const (
	maxPortraitSize = 1 << 19
	maxPortraitSide = 4096
	// maxPrereqDepth is how deep lists of prerequisites may be nested, as what walks them recurses.
	maxPrereqDepth = 32
)

const (
	// fieldModifierTree holds the whole modifiers, while fieldModifiers only says which are enabled.
	fieldModifierTree = "modifierTree"
	fieldWeapons      = "weapons"
)

// nothingPattern matches what stands for a weapon lacking something, such as a parry.
var nothingPattern = regexp.MustCompile(`(?i)^\s*(?:[-–—]?|0|no.*|.*spec.*)\s*$`)

// Details holds the parts of an item that have forms of their own, in the JSON form character files have them in, and
// what these forms offer to choose from. An edit takes the same fields back.
type Details struct {
	Fields     map[string]any     `json:"fields"`
	Attributes []*AttributeChoice `json:"attributes"`
	Locations  []*AttributeChoice `json:"locations"`
}

// technique holds what only a technique has.
type technique struct {
	Default *gurps.SkillDefault `json:"default"`
	Limit   *fxp.Int            `json:"limit,omitzero"`
}

// detail creates a field for a part of an item. The change returns false if it can't be made.
func detail[T any](name string, get func() T, change func(value T) bool) field {
	return field{
		name: name,
		get: func() any {
			data, err := jsonv2.Marshal(get())
			if err != nil {
				slog.Error("unable to encode a part of an item", "part", name, "error", err)
				return nil
			}
			return json.RawMessage(data)
		},
		set: func(raw json.RawMessage) error {
			var value T
			if err := jsonv2.Unmarshal(raw, &value); err != nil || !change(value) {
				return &EditError{Code: CodeBadDetail, Field: name}
			}
			var plain any
			if err := json.Unmarshal(raw, &plain); err != nil || !validWeapons(plain) {
				return &EditError{Code: CodeBadWeapon, Field: name}
			}
			return nil
		},
	}
}

func prereqsDetail(p **gurps.PrereqList) field {
	return detail("prereqs", func() *gurps.PrereqList { return (*p).CloneResolvingEmpty(false, false) },
		func(value *gurps.PrereqList) bool {
			*p = value
			return validPrereqs(value, 0)
		})
}

func validPrereqs(list *gurps.PrereqList, depth int) bool {
	if list == nil || depth > maxPrereqDepth {
		return false
	}
	for _, one := range list.Prereqs {
		if inner, ok := one.(*gurps.PrereqList); ok && !validPrereqs(inner, depth+1) {
			return false
		}
	}
	return true
}

func featuresDetail(p *gurps.Features) field {
	return detail("features", func() gurps.Features { return append(gurps.Features{}, *p...) },
		func(value gurps.Features) bool {
			*p = value
			return true
		})
}

// listDetail is a detail that is a list, such as that of an item's weapons.
func listDetail[T any](name string, p *[]*T) field {
	return detail(name, func() []*T { return append([]*T{}, *p...) }, func(value []*T) bool {
		*p = value
		return !slices.Contains(value, nil)
	})
}

func traitDetails(t *gurps.Trait, d *gurps.TraitEditData) []field {
	modifiers, prereqs := listDetail(fieldModifierTree, &d.Modifiers), prereqsDetail(&d.Prereq)
	if t.Container() {
		return []field{modifiers, prereqs}
	}
	return []field{modifiers, prereqs, featuresDetail(&d.Features), listDetail(fieldWeapons, &d.Weapons)}
}

func skillDetails(s *gurps.Skill, d *gurps.SkillEditData) []field {
	if s.Container() {
		return nil
	}
	fields := []field{prereqsDetail(&d.Prereq), featuresDetail(&d.Features), listDetail(fieldWeapons, &d.Weapons)}
	if !s.IsTechnique() {
		return append(fields, listDetail("defaults", &d.Defaults))
	}
	return append(fields, detail("technique", func() *technique {
		return &technique{Default: d.TechniqueDefault, Limit: d.TechniqueLimitModifier}
	}, func(value *technique) bool {
		if value == nil || value.Default == nil {
			return false
		}
		d.TechniqueDefault = value.Default
		d.TechniqueLimitModifier = value.Limit
		return true
	}))
}

func spellDetails(s *gurps.Spell, d *gurps.SpellEditData) []field {
	if s.Container() {
		return nil
	}
	return []field{prereqsDetail(&d.Prereq), listDetail(fieldWeapons, &d.Weapons)}
}

func equipmentDetails(e *gurps.Equipment, d *gurps.EquipmentEditData) []field {
	if e.IsGroup() {
		return nil
	}
	return []field{
		listDetail(fieldModifierTree, &d.Modifiers),
		prereqsDetail(&d.Prereq),
		featuresDetail(&d.Features),
		listDetail(fieldWeapons, &d.Weapons),
	}
}

// validWeapons returns false if a weapon anywhere in the JSON value has a text that means nothing, which the model
// would drop without a word.
func validWeapons(value any) bool {
	switch v := value.(type) {
	case []any:
		for _, one := range v {
			if !validWeapons(one) {
				return false
			}
		}
	case map[string]any:
		if _, ok := v["damage"].(map[string]any); ok && !validWeapon(v) {
			return false
		}
		for _, one := range v {
			if !validWeapons(one) {
				return false
			}
		}
	}
	return true
}

func validWeapon(given map[string]any) bool {
	data, err := json.Marshal(given)
	if err != nil {
		return false
	}
	var weapon gurps.Weapon
	if err = jsonv2.Unmarshal(data, &weapon); err != nil {
		return false
	}
	if data, err = jsonv2.Marshal(&weapon); err != nil {
		return false
	}
	var understood map[string]any
	if err = json.Unmarshal(data, &understood); err != nil {
		return false
	}
	fields := []string{"accuracy", "range", "rate_of_fire", "shots", "bulk", "recoil"}
	if weapon.IsMelee() {
		fields = []string{"reach", "parry", "block"}
	}
	for _, name := range append(fields, "strength") {
		text, _ := given[name].(string) //nolint:errcheck // Not being a text is as good as being empty
		if _, ok := understood[name]; !ok && !nothingPattern.MatchString(text) {
			return false
		}
	}
	return true
}

// viewDetails returns the details of the item the edit names or, if it names one of the library's files, those of a
// modifier in it, as they are to be added to an item.
func (c *edit) viewDetails(e *gurps.Entity) (*Details, error) {
	var fields []field
	var err error
	switch c.List {
	case listTraits:
		fields, err = detailsOf(c, traitList(e))
	case listSkills:
		fields, err = detailsOf(c, skillList(e))
	case listSpells:
		fields, err = detailsOf(c, spellList(e))
	case listCarried, listOther:
		fields, err = detailsOf(c, equipmentList(e, c.List == listCarried))
	case listTraitModifiers:
		fields, err = libraryModifier(c, traitModifierList(e))
	case listEquipmentModifiers:
		fields, err = libraryModifier(c, equipmentModifierList(e))
	default:
		err = &EditError{Code: CodeBadEdit}
	}
	if err != nil {
		return nil, err
	}
	d := &Details{Fields: fieldValues(fields), Attributes: []*AttributeChoice{}, Locations: []*AttributeChoice{}}
	choices, _ := gurps.AttributeChoices(e, "", gurps.TenFlag|gurps.SizeFlag|gurps.DodgeFlag|gurps.ParryFlag|
		gurps.BlockFlag|gurps.MoveFlag, "10")
	for _, one := range choices {
		d.Attributes = append(d.Attributes, &AttributeChoice{ID: one.Key, Name: one.Title})
	}
	for _, one := range e.SheetSettings.BodyType.UniqueHitLocations(e) {
		d.Locations = append(d.Locations, &AttributeChoice{ID: one.ID(), Name: one.ChoiceName})
	}
	return d, nil
}

func detailsOf[T gurps.Node[T]](c *edit, list *itemList[T]) ([]field, error) {
	var none T
	item := find(list.get(), c.ID)
	if item == none {
		return nil, &EditError{Code: CodeGone}
	}
	return list.details(item), nil
}

// modifierList describes the modifiers in the library, which are not in a list of a sheet.
func modifierList[T gurps.Node[T]](e *gurps.Entity, name, ext string,
	load func(fsys fs.FS, name string) ([]T, error),
) *itemList[T] {
	return &itemList[T]{owner: e, name: name, ext: ext, load: load}
}

func traitModifierList(e *gurps.Entity) *itemList[*gurps.TraitModifier] {
	return modifierList(e, listTraitModifiers, gurps.TraitModifiersExt, gurps.NewTraitModifiersFromFile)
}

func equipmentModifierList(e *gurps.Entity) *itemList[*gurps.EquipmentModifier] {
	return modifierList(e, listEquipmentModifiers, gurps.EquipmentModifiersExt, gurps.NewEquipmentModifiersFromFile)
}

func libraryModifier[T gurps.Node[T]](c *edit, list *itemList[T]) ([]field, error) {
	var none T
	item, err := taken(c, list)
	if err != nil {
		return nil, err
	}
	item = item.Clone(gurps.LibraryFile{Library: libraryKey, Path: c.File}, list.owner, none, gurps.Reference)
	return []field{detail("modifier", func() T { return item }, nil)}, nil
}

// setPortrait replaces the portrait with the image whose base64 form the value is, or removes it if that is empty.
func (c *edit) setPortrait(e *gurps.Entity) error {
	if c.Value == nil {
		return &EditError{Code: CodeBadEdit}
	}
	data, err := base64.StdEncoding.DecodeString(*c.Value)
	if err != nil || len(data) > maxPortraitSize {
		return &EditError{Code: CodeBadImage}
	}
	if len(data) != 0 {
		config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil || config.Width > maxPortraitSide || config.Height > maxPortraitSide {
			return &EditError{Code: CodeBadImage}
		}
	}
	e.Profile.SetPortraitData(data)
	return nil
}
