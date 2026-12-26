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
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/difficulty"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/frequency"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/selfctrl"
)

const (
	maxSizeModifier = 99
	maxPrereqCount  = 999
)

// field is one value of a sheet the client may change. What get returns becomes the JSON that set takes.
type field struct {
	get  func() any
	set  func(value json.RawMessage) error
	name string
}

// Option is a modifier of a trait or a piece of equipment.
type Option struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Depth     int    `json:"depth"`
	Container bool   `json:"container"`
	Enabled   bool   `json:"enabled"`
}

func fieldValues(fields []field) map[string]any {
	values := make(map[string]any, len(fields))
	for _, one := range fields {
		values[one.name] = one.get()
	}
	return values
}

func setFields(fields []field, values map[string]json.RawMessage) error {
	for name := range values {
		if !slices.ContainsFunc(fields, func(one field) bool { return one.name == name }) {
			return &EditError{Code: CodeBadEdit, Field: name}
		}
	}
	for _, one := range fields {
		if value, ok := values[one.name]; ok {
			if err := one.set(value); err != nil {
				return err
			}
		}
	}
	return nil
}

// newField creates a field whose set hands the decoded value to change, which returns the code of what is wrong with
// it, if anything.
func newField[T any](name string, get func() T, change func(value T) string) field {
	return field{
		name: name,
		get:  func() any { return get() },
		set: func(raw json.RawMessage) error {
			var value T
			code := CodeBadEdit
			if err := json.Unmarshal(raw, &value); err == nil {
				code = change(value)
			}
			if code != "" {
				return &EditError{Code: code, Field: name}
			}
			return nil
		},
	}
}

func text(name string, p *string) field {
	return newField(name, func() string { return *p }, func(value string) string {
		*p = value
		return ""
	})
}

// optionalText is a text that may not apply, which the client sees as empty.
func optionalText(name string, p **string) field {
	return newField(name, func() string {
		if *p == nil {
			return ""
		}
		return **p
	}, func(value string) string {
		if *p != nil || value != "" {
			*p = &value
		}
		return ""
	})
}

// amountText is a text that starts with a number, unless it is a script.
func amountText(name string, p *string) field {
	return newField(name, func() string { return *p }, func(value string) string {
		*p = normalizeNumber(value)
		return ""
	})
}

func tags[T ~[]string](name string, p *T) field {
	return newField(name, func() string { return gurps.CombineTags(*p) }, func(value string) string {
		list := gurps.ExtractTags(value)
		slices.Sort(list)
		*p = list
		return ""
	})
}

func flag(name string, p *bool) field {
	return newField(name, func() bool { return *p }, func(value bool) string {
		*p = value
		return ""
	})
}

func integer(name string, p *int, minimum, maximum int) field {
	return newField(name, func() string { return strconv.Itoa(*p) }, func(value string) string {
		number, code := parseNumber(value, fxp.FromInteger(minimum), fxp.FromInteger(maximum))
		if code == "" && number != number.Floor() {
			code = CodeBadNumber
		}
		if code == "" {
			*p = number.AsInteger[int]()
		}
		return code
	})
}

func number(name string, p *fxp.Int, minimum, maximum fxp.Int) field {
	return newField(name, func() string { return p.String() }, func(value string) string {
		result, code := parseNumber(value, minimum, maximum)
		if code == "" {
			*p = result
		}
		return code
	})
}

func choice[T comparable](name string, p *T, choices []T) field {
	return newField(name, func() T { return *p }, func(value T) string {
		if !slices.Contains(choices, value) {
			return CodeBadEdit
		}
		*p = value
		return ""
	})
}

func difficultyLevel(p *difficulty.Level, choices []difficulty.Level) field {
	return newField("difficulty", func() string { return p.Key() }, func(value string) string {
		level, known := difficulty.ExtractKnownLevel(value)
		if !known || !slices.Contains(choices, level) {
			return CodeBadEdit
		}
		*p = level
		return ""
	})
}

func difficultyFields(e *gurps.Entity, p *gurps.AttributeDifficulty) []field {
	return []field{
		newField("attribute", func() string { return p.Attribute }, func(value string) string {
			if !slices.ContainsFunc(skillAttributes(e), func(one *AttributeChoice) bool { return one.ID == value }) {
				return CodeBadEdit
			}
			p.Attribute = value
			return ""
		}),
		difficultyLevel(&p.Difficulty, difficulty.Levels),
	}
}

// options is the tree of modifiers. The client gets all of them and sends whether to enable those it changes, by ID.
func options[T gurps.Node[T]](list []T, setEnabled func(one T, enabled bool)) field {
	return field{
		name: "modifiers",
		get: func() any {
			result := []*Option{}
			gurps.Traverse(func(one T) bool {
				depth := 0
				var none T
				for parent := one.Parent(); parent != none; parent = parent.Parent() {
					depth++
				}
				result = append(result, &Option{
					ID:        string(one.ID()),
					Name:      one.String(),
					Depth:     depth,
					Container: one.Container(),
					Enabled:   one.Enabled(),
				})
				return false
			}, false, false, list...)
			return result
		},
		set: func(raw json.RawMessage) error {
			var changes map[string]bool
			if json.Unmarshal(raw, &changes) != nil {
				return &EditError{Code: CodeBadEdit, Field: "modifiers"}
			}
			gurps.Traverse(func(one T) bool {
				if enabled, ok := changes[string(one.ID())]; ok && !one.Container() {
					setEnabled(one, enabled)
					delete(changes, string(one.ID()))
				}
				return false
			}, false, false, list...)
			if len(changes) != 0 {
				return &EditError{Code: CodeGone}
			}
			return nil
		},
	}
}

func nodeFields(p *gurps.NodeSyncData) []field {
	return []field{
		text("name", &p.Name),
		text("notes", &p.LocalNotes),
		tags("tags", &p.Tags),
		text("pageRef", &p.PageRef),
	}
}

func traitFields(t *gurps.Trait, d *gurps.TraitEditData) []field {
	fields := append(nodeFields(&d.NodeSyncData),
		text("userNotes", &d.UserDesc),
		flag("disabled", &d.Disabled),
		newField("selfControl", func() selfctrl.Roll { return d.SelfControl }, func(value selfctrl.Roll) string {
			if !slices.Contains(selfctrl.Rolls, value) {
				return CodeBadEdit
			}
			if value == selfctrl.None && d.SelfControl != selfctrl.None {
				d.SelfControlAdj = selfctrl.NoAdjustment
			}
			d.SelfControl = value
			return ""
		}),
		choice("frequency", &d.Frequency, frequency.Rolls),
		options(d.Modifiers, func(one *gurps.TraitModifier, enabled bool) { one.Disabled = !enabled }))
	if t.Container() {
		return fields
	}
	return append(fields,
		number("basePoints", &d.BasePoints, -fxp.MaxBasePoints, fxp.MaxBasePoints),
		flag("canLevel", &d.CanLevel),
		number("levels", &d.Levels, 0, fxp.MaxBasePoints),
		number("pointsPerLevel", &d.PointsPerLevel, -fxp.MaxBasePoints, fxp.MaxBasePoints),
		flag("roundDown", &d.RoundCostDown))
}

func skillFields(s *gurps.Skill, d *gurps.SkillEditData) []field {
	fields := nodeFields(&d.SkillSyncData)
	if s.Container() {
		return fields
	}
	fields = append(fields,
		text("specialization", &d.Specialization),
		text("optionalSpecialization", &d.OptionalSpecialization),
		optionalText("techLevel", &d.TechLevel),
		number(fieldPoints, &d.Points, 0, fxp.MaxBasePoints))
	if s.IsTechnique() {
		return append(fields, difficultyLevel(&d.Difficulty.Difficulty, difficulty.TechniqueLevels))
	}
	return append(fields, difficultyFields(gurps.EntityFromNode(s), &d.Difficulty)...)
}

func spellFields(s *gurps.Spell, d *gurps.SpellEditData) []field {
	fields := nodeFields(&d.SpellSyncData)
	if s.Container() {
		return fields
	}
	fields = append(fields,
		optionalText("techLevel", &d.TechLevel),
		number(fieldPoints, &d.Points, 0, fxp.MaxBasePoints),
		tags("colleges", &d.College),
		text("class", &d.Class),
		text("powerSource", &d.PowerSource),
		text("resist", &d.Resist),
		text("cost", &d.CastingCost),
		text("maintain", &d.MaintenanceCost),
		text("castingTime", &d.CastingTime),
		text("duration", &d.Duration),
		integer("prereqCount", &d.PrereqCount, 0, maxPrereqCount))
	if s.IsRitualMagic() {
		return append(fields, difficultyLevel(&d.Difficulty.Difficulty, difficulty.TechniqueLevels))
	}
	return append(fields, difficultyFields(gurps.EntityFromNode(s), &d.Difficulty)...)
}

func equipmentFields(e *gurps.Equipment, d *gurps.EquipmentEditData, carried bool) []field {
	fields := []field{
		text("name", &d.Name),
		text("notes", &d.LocalNotes),
		tags("tags", &d.Tags),
		text("pageRef", &d.PageRef),
	}
	if carried {
		fields = append(fields, flag("equipped", &d.Equipped))
	}
	if e.IsGroup() {
		return fields
	}
	return append(fields,
		number("quantity", &d.Quantity, 0, fxp.Max-1),
		amountText("value", &d.BaseValue),
		amountText("weight", &d.BaseWeight),
		text("techLevel", &d.TechLevel),
		text("legalityClass", &d.LegalityClass),
		integer("maxUses", &d.MaxUses, 0, gurps.MaxEquipmentMaxUses),
		integer("uses", &d.Uses, 0, gurps.MaxEquipmentMaxUses),
		number("level", &d.Level, 0, fxp.Max),
		number("ratedST", &d.RatedST, 0, fxp.Max),
		options(d.Modifiers, func(one *gurps.EquipmentModifier, enabled bool) { one.Disabled = !enabled }))
}

func noteFields(d *gurps.NoteEditData) []field {
	return []field{text("text", &d.MarkDown), tags("tags", &d.Tags), text("pageRef", &d.PageRef)}
}

func profileFields(e *gurps.Entity) []field {
	p := &e.Profile
	s := e.SheetSettings
	return []field{
		text("name", &p.Name),
		text("player", &p.PlayerName),
		text("title", &p.Title),
		text("organization", &p.Organization),
		text("religion", &p.Religion),
		text("techLevel", &p.TechLevel),
		text("age", &p.Age),
		text("birthday", &p.Birthday),
		text("eyes", &p.Eyes),
		text("hair", &p.Hair),
		text("skin", &p.Skin),
		text("handedness", &p.Handedness),
		text("gender", &p.Gender),
		newField("height", func() string { return s.FormatHeight(p.Height) }, func(value string) string {
			height, err := fxp.LengthFromString(orZero(value), s.DefaultLengthUnits)
			if err != nil || height < 0 {
				return CodeBadLength
			}
			p.Height = height
			return ""
		}),
		newField("weight", func() string { return s.FormatBodyWeight(p.Weight) }, func(value string) string {
			weight, err := fxp.WeightFromString(orZero(value), s.DefaultWeightUnits)
			if err != nil || weight < 0 {
				return CodeBadWeight
			}
			p.Weight = weight
			return ""
		}),
		newField("sizeModifier", func() string { return strconv.Itoa(p.AdjustedSizeModifier()) },
			func(value string) string {
				size := p.AdjustedSizeModifier()
				one := integer("", &size, -maxSizeModifier, maxSizeModifier)
				raw, err := json.Marshal(value)
				if err != nil || one.set(raw) != nil {
					return CodeBadNumber
				}
				p.SetAdjustedSizeModifier(size)
				return ""
			}),
	}
}

func orZero(value string) string {
	if value = normalizeNumber(value); value == "" {
		return "0"
	}
	return value
}

func parseNumber(value string, minimum, maximum fxp.Int) (result fxp.Int, code string) {
	result, err := fxp.FromString(orZero(value))
	if err != nil || result < minimum || result > maximum {
		return 0, CodeBadNumber
	}
	return result, ""
}

var leadingNumber = regexp.MustCompile(`^([-+]?)(\d+),(\d+)(\D.*)?$`)

// normalizeNumber replaces the decimal comma of a leading number, which GCS would ignore. A comma ahead of exactly
// three digits separates thousands instead, as in the numbers the sheet shows.
func normalizeNumber(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\u2212", "-"))
	parts := leadingNumber.FindStringSubmatch(value)
	if len(parts) == 0 {
		return value
	}
	thousands := len(parts[3]) == 3 && len(parts[2]) <= 3 && parts[2][0] != '0'
	if thousands || strings.HasPrefix(parts[4], ",") || strings.HasPrefix(parts[4], ".") {
		return value
	}
	return parts[1] + parts[2] + "." + parts[3] + parts[4]
}
