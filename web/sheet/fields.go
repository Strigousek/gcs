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
	"cmp"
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

const (
	fieldModifiers  = "modifiers"
	fieldSwitchedOn = "switchedOn"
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
	Choice    string `json:"choice"` // For a container only one of whose options can be enabled, whether it has to be
	Depth     int    `json:"depth"`
	Container bool   `json:"container"`
	Enabled   bool   `json:"enabled"`
}

const (
	choiceMandatory = "mandatory"
	choiceOptional  = "optional"
)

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

// optionalText is a text that is only present if it applies, which it does not when empty.
func optionalText(name string, p **string) field {
	return newField(name, func() string {
		if *p == nil {
			return ""
		}
		return **p
	}, func(value string) string {
		if *p = &value; value == "" {
			*p = nil
		}
		return ""
	})
}

// amountText is an amount or a script. The code is for an amount that is not a number.
func amountText(name string, p *string, code string) field {
	return newField(name, func() string { return *p }, func(value string) string {
		normalized, ok := normalizeNumbers(value)
		if !ok {
			return code
		}
		*p = normalized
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
func options[T gurps.Node[T]](list []T) field {
	return field{
		name: fieldModifiers,
		get: func() any {
			result := []*Option{}
			gurps.Traverse(func(one T) bool {
				depth := 0
				var none T
				for parent := one.Parent(); parent != none; parent = parent.Parent() {
					depth++
				}
				pick := ""
				switch {
				case gurps.IsMandatoryModifierChoice(one):
					pick = choiceMandatory
				case gurps.IsModifierChoice(one):
					pick = choiceOptional
				}
				result = append(result, &Option{
					ID:        string(one.ID()),
					Name:      one.String(),
					Choice:    pick,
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
				return &EditError{Code: CodeBadEdit, Field: fieldModifiers}
			}
			var changed []T
			gurps.Traverse(func(one T) bool {
				if _, ok := changes[string(one.ID())]; ok && !one.Container() {
					changed = append(changed, one)
				}
				return false
			}, false, false, list...)
			if len(changed) != len(changes) {
				return &EditError{Code: CodeGone}
			}
			targets, enabled := gurps.ModifierEnabledChanges(changed, func(one T) bool {
				return changes[string(one.ID())]
			})
			for _, one := range targets {
				gurps.SetModifierEnabled(one, enabled[one])
			}
			return nil
		},
	}
}

// withSwitch adds the switch of the item's features, if it has one.
func withSwitch(fields []field, item gurps.FeatureSwitcher, p *gurps.ItemSwitch) []field {
	if !item.HasSwitchableFeatures() {
		return fields
	}
	return append(fields, flag(fieldSwitchedOn, &p.SwitchedOn))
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
		options(d.Modifiers))
	if t.Container() {
		return fields
	}
	return append(withSwitch(fields, t, &d.ItemSwitch),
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
	fields = append(withSwitch(fields, s, &d.ItemSwitch), number(fieldPoints, &d.Points, 0, fxp.MaxBasePoints))
	if s.IsTechnique() {
		return append(fields, difficultyLevel(&d.Difficulty.Difficulty, difficulty.TechniqueLevels))
	}
	fields = append(fields,
		text("specialization", &d.Specialization),
		text("optionalSpecialization", &d.OptionalSpecialization),
		optionalText("techLevel", &d.TechLevel))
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
	return append(withSwitch(fields, e, &d.ItemSwitch),
		number(fieldQuantity, &d.Quantity, 0, fxp.Max-1),
		amountText("value", &d.BaseValue, CodeBadValue),
		amountText("weight", &d.BaseWeight, CodeBadWeight),
		text("techLevel", &d.TechLevel),
		text("legalityClass", &d.LegalityClass),
		integer("maxUses", &d.MaxUses, 0, gurps.MaxEquipmentMaxUses),
		integer("uses", &d.Uses, 0, gurps.MaxEquipmentMaxUses),
		number("level", &d.Level, 0, fxp.Max),
		number("ratedST", &d.RatedST, 0, fxp.Max),
		options(d.Modifiers))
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
			amount, ok := amount(value)
			height, err := fxp.LengthFromString(amount, s.DefaultLengthUnits)
			if !ok || err != nil || height < 0 {
				return CodeBadLength
			}
			p.Height = height
			return ""
		}),
		newField("weight", func() string { return s.FormatBodyWeight(p.Weight) }, func(value string) string {
			amount, ok := amount(value)
			weight, err := fxp.WeightFromString(amount, s.DefaultWeightUnits)
			if !ok || err != nil || weight < 0 {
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

func parseNumber(value string, minimum, maximum fxp.Int) (result fxp.Int, code string) {
	value, ok := amount(value)
	result, err := fxp.FromString(value)
	if !ok || err != nil || result < minimum || result > maximum {
		return 0, CodeBadNumber
	}
	return result, ""
}

// amount returns the text of an amount, which is zero if left empty, the way GCS reads it.
func amount(value string) (normalized string, ok bool) {
	value = replaceMinus(value)
	if value == "" {
		return "0", true
	}
	return normalizeCommas(value)
}

var (
	// arithmeticPattern matches what can't hold a comma that is not part of a number: a number with an optional unit,
	// or a calculation without any functions.
	arithmeticPattern = regexp.MustCompile(`^(?:[-+]?[\d.,]+\s*[\p{L}#$€'"]*\.?|[\d.,\s+*/()-]+)$`)
	numberPattern     = regexp.MustCompile(`[\d.,]*,[\d.,]*`)
	thousandsPattern  = regexp.MustCompile(`^[1-9]\d{0,2}(?:,\d{3})+(?:\.\d*)?$`)
	decimalPattern    = regexp.MustCompile(`^\d*,\d+$`)
)

// normalizeNumbers is normalizeCommas for a text that can also be a script, whose commas it leaves alone.
func normalizeNumbers(value string) (normalized string, ok bool) {
	if value = replaceMinus(value); !arithmeticPattern.MatchString(value) {
		return value, true
	}
	return normalizeCommas(value)
}

// normalizeCommas replaces decimal commas, which GCS would ignore. A comma ahead of exactly three digits separates
// thousands instead, as in the numbers the sheet shows. It returns false if a comma can be neither.
func normalizeCommas(value string) (normalized string, ok bool) {
	ok = true
	normalized = numberPattern.ReplaceAllStringFunc(value, func(number string) string {
		switch {
		case thousandsPattern.MatchString(number):
			return number
		case decimalPattern.MatchString(number):
			before, after, _ := strings.Cut(number, ",")
			return cmp.Or(before, "0") + "." + after
		default:
			ok = false
			return number
		}
	})
	return normalized, ok
}

func replaceMinus(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\u2212", "-"))
}
