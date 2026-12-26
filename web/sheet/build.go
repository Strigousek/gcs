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
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/encumbrance"
	"github.com/richardwilkes/toolbox/v3/tid"
	"github.com/richardwilkes/toolbox/v3/xbytes"
)

// Sheet is a character sheet as the web client sees it. Numbers that carry units or formatting are strings.
type Sheet struct {
	Profile              Profile        `json:"profile"`
	Points               Points         `json:"points"`
	Primary              []*Attribute   `json:"primary"`
	Secondary            []*Attribute   `json:"secondary"`
	Pools                []*Attribute   `json:"pools"`
	Thrust               string         `json:"thrust"`
	Swing                string         `json:"swing"`
	Lift                 Lift           `json:"lift"`
	Encumbrance          []*Encumbrance `json:"encumbrance"`
	Body                 Body           `json:"body"`
	Reactions            []*Modifier    `json:"reactions"`
	ConditionalModifiers []*Modifier    `json:"conditionalModifiers"`
	Melee                []*Melee       `json:"melee"`
	Ranged               []*Ranged      `json:"ranged"`
	Traits               []*Trait       `json:"traits"`
	Skills               []*Skill       `json:"skills"`
	Spells               []*Spell       `json:"spells"`
	Carried              []*Equipment   `json:"carried"`
	Other                []*Equipment   `json:"other"`
	CarriedWeight        string         `json:"carriedWeight"`
	CarriedValue         string         `json:"carriedValue"`
	OtherValue           string         `json:"otherValue"`
	Notes                []*Note        `json:"notes"`
	// PointsRecord holds the latest first.
	PointsRecord []*PointsRecord `json:"pointsRecord"`
	// SkillAttributes are the attributes a skill or spell may be based on.
	SkillAttributes []*AttributeChoice `json:"skillAttributes"`
}

// PointsRecord says when and why the character got points.
type PointsRecord struct {
	When   time.Time `json:"when"`
	Points string    `json:"points"`
	Reason string    `json:"reason"`
}

// AttributeChoice is an attribute to choose.
type AttributeChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Profile holds who the character is.
type Profile struct {
	Name         string `json:"name"`
	Player       string `json:"player"`
	Title        string `json:"title"`
	Organization string `json:"organization"`
	Religion     string `json:"religion"`
	TechLevel    string `json:"techLevel"`
	SizeModifier int    `json:"sizeModifier"`
	Age          string `json:"age"`
	Birthday     string `json:"birthday"`
	Eyes         string `json:"eyes"`
	Hair         string `json:"hair"`
	Skin         string `json:"skin"`
	Handedness   string `json:"handedness"`
	Gender       string `json:"gender"`
	Height       string `json:"height"`
	Weight       string `json:"weight"`
	Portrait     string `json:"portrait,omitempty"` // A data URL
}

// Points holds where the character's points went.
type Points struct {
	Total         string `json:"total"`
	Unspent       string `json:"unspent"`
	Ancestry      string `json:"ancestry"`
	Attributes    string `json:"attributes"`
	Advantages    string `json:"advantages"`
	Disadvantages string `json:"disadvantages"`
	Quirks        string `json:"quirks"`
	Skills        string `json:"skills"`
	Spells        string `json:"spells"`
}

// Attribute holds a primary or secondary attribute, or a pool. State is only set for a pool.
type Attribute struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"fullName"`
	Current  string `json:"current"`
	Maximum  string `json:"maximum"`
	Points   string `json:"points"`
	State    string `json:"state,omitempty"`
	StateTip string `json:"stateTip,omitempty"`
	// Fixed is whether the maximum is only worked out from other attributes.
	Fixed bool `json:"fixed"`
	// Increasing is whether a pool counts up from its maximum rather than down.
	Increasing bool `json:"increasing"`
}

// Lift holds the weights the character can lift and move.
type Lift struct {
	Basic         string `json:"basic"`
	OneHanded     string `json:"oneHanded"`
	TwoHanded     string `json:"twoHanded"`
	Shove         string `json:"shove"`
	RunningShove  string `json:"runningShove"`
	CarryOnBack   string `json:"carryOnBack"`
	ShiftSlightly string `json:"shiftSlightly"`
}

// Encumbrance holds what one encumbrance level does to the character.
type Encumbrance struct {
	Level   int    `json:"level"`
	MaxLoad string `json:"maxLoad"`
	Move    int    `json:"move"`
	Dodge   int    `json:"dodge"`
	Current bool   `json:"current"`
}

// Body holds the hit location table.
type Body struct {
	Name      string         `json:"name"`
	Locations []*HitLocation `json:"locations"`
}

// HitLocation is one row of the hit location table.
type HitLocation struct {
	Roll    string `json:"roll"`
	Where   string `json:"where"`
	Penalty int    `json:"penalty"`
	DR      string `json:"dr"`
	Notes   string `json:"notes"`
	Depth   int    `json:"depth"`
}

// Modifier is a reaction or a conditional modifier.
type Modifier struct {
	Total     string   `json:"total"`
	Situation string   `json:"situation"`
	Group     string   `json:"group"`
	Sources   []string `json:"sources"`
}

// Weapon holds what melee and ranged weapons share.
type Weapon struct {
	Name     string `json:"name"`
	Notes    string `json:"notes"`
	Usage    string `json:"usage"`
	Level    string `json:"level"`
	Damage   string `json:"damage"`
	Strength string `json:"strength"`
}

// Melee is a melee weapon.
type Melee struct {
	Weapon
	Parry string `json:"parry"`
	Block string `json:"block"`
	Reach string `json:"reach"`
}

// Ranged is a ranged weapon.
type Ranged struct {
	Weapon
	Accuracy   string `json:"accuracy"`
	Range      string `json:"range"`
	RateOfFire string `json:"rateOfFire"`
	Shots      string `json:"shots"`
	Bulk       string `json:"bulk"`
	Recoil     string `json:"recoil"`
}

// Item holds what every row of a sheet's lists shares. The rows are in display order, each container directly ahead of
// what it holds, which is one Depth deeper.
type Item struct {
	ID        tid.TID  `json:"id"`
	Depth     int      `json:"depth"`
	Container bool     `json:"container"`
	Name      string   `json:"name"`
	Modifiers string   `json:"modifiers"`
	Notes     string   `json:"notes"`
	Problem   string   `json:"problem"` // Why the prerequisites are unmet
	PageRef   string   `json:"pageRef"`
	Tags      []string `json:"tags"`
	// Fields holds the values the client may edit, or nil if another item put this one on the sheet.
	Fields map[string]any `json:"fields,omitempty"`
}

// Trait is a row of the traits list.
type Trait struct {
	Item
	UserNotes string `json:"userNotes"`
	Points    string `json:"points"`
	Disabled  bool   `json:"disabled"`
}

// Skill is a row of the skills list.
type Skill struct {
	Item
	Level         string `json:"level"`
	RelativeLevel string `json:"relativeLevel"`
	Difficulty    string `json:"difficulty"`
	Points        string `json:"points"`
}

// Spell is a row of the spells list.
type Spell struct {
	Skill
	Class       string   `json:"class"`
	Colleges    []string `json:"colleges"`
	Cost        string   `json:"cost"`
	Maintain    string   `json:"maintain"`
	CastingTime string   `json:"castingTime"`
	Duration    string   `json:"duration"`
	Resist      string   `json:"resist"`
}

// Equipment is a row of either equipment list.
type Equipment struct {
	Item
	Quantity       string `json:"quantity"`
	Equipped       bool   `json:"equipped"`
	Uses           int    `json:"uses"`
	MaxUses        int    `json:"maxUses"`
	TechLevel      string `json:"techLevel"`
	LegalityClass  string `json:"legalityClass"`
	Cost           string `json:"cost"`
	ExtendedCost   string `json:"extendedCost"`
	Weight         string `json:"weight"`
	ExtendedWeight string `json:"extendedWeight"`
}

// Note is a row of the notes list. Its Name holds Markdown.
type Note struct {
	Item
}

func build(e *gurps.Entity) *Sheet {
	s := e.SheetSettings
	units := s.DefaultWeightUnits
	pb := e.PointsBreakdown()
	total := e.TotalPoints
	if s.ExcludeUnspentPointsFromTotal {
		total = pb.Total()
	}
	sheet := &Sheet{
		Profile: buildProfile(e),
		Points: Points{
			Total:         total.Comma(),
			Unspent:       e.UnspentPoints().Comma(),
			Ancestry:      pb.Ancestry.Comma(),
			Attributes:    pb.Attributes.Comma(),
			Advantages:    pb.Advantages.Comma(),
			Disadvantages: pb.Disadvantages.Comma(),
			Quirks:        pb.Quirks.Comma(),
			Skills:        pb.Skills.Comma(),
			Spells:        pb.Spells.Comma(),
		},
		Primary:   []*Attribute{},
		Secondary: []*Attribute{},
		Pools:     []*Attribute{},
		Thrust:    gurps.Roller.Format(e.Thrust()),
		Swing:     gurps.Roller.Format(e.Swing()),
		Lift: Lift{
			Basic:         units.Format(e.BasicLift()),
			OneHanded:     units.Format(e.OneHandedLift()),
			TwoHanded:     units.Format(e.TwoHandedLift()),
			Shove:         units.Format(e.ShoveAndKnockOver()),
			RunningShove:  units.Format(e.RunningShoveAndKnockOver()),
			CarryOnBack:   units.Format(e.CarryOnBack()),
			ShiftSlightly: units.Format(e.ShiftSlightly()),
		},
		Body:                 Body{Name: s.BodyType.Name, Locations: addLocations(e, []*HitLocation{}, 0, s.BodyType.Locations)},
		Reactions:            buildModifiers(e.Reactions()),
		ConditionalModifiers: buildModifiers(e.ConditionalModifiers()),
		Melee:                []*Melee{},
		Ranged:               []*Ranged{},
		Traits:               buildTraits(e),
		Skills:               buildSkills(e),
		Spells:               buildSpells(e),
		Carried:              buildEquipment(e, e.CarriedEquipment, true),
		Other:                buildEquipment(e, e.OtherEquipment, false),
		CarriedWeight:        s.FormatEquipmentWeight(e.WeightCarried(false)),
		CarriedValue:         s.FormatEquipmentValue(e.WealthCarried()),
		OtherValue:           s.FormatEquipmentValue(e.WealthNotCarried()),
		Notes:                buildNotes(e),
		PointsRecord:         []*PointsRecord{},
		SkillAttributes:      skillAttributes(e),
	}
	for _, one := range e.PointsRecord {
		sheet.PointsRecord = append(sheet.PointsRecord, &PointsRecord{
			When:   time.Time(one.When).Truncate(time.Second), // As in the file
			Points: one.Points.StringWithSign(),
			Reason: one.Reason,
		})
	}
	addAttributes(e, sheet)
	currentLevel := e.EncumbranceLevel(false)
	for _, level := range encumbrance.Levels {
		sheet.Encumbrance = append(sheet.Encumbrance, &Encumbrance{
			Level:   -level.Penalty().AsInteger[int](),
			MaxLoad: units.Format(e.MaximumCarry(level)),
			Move:    e.Move(level),
			Dodge:   e.Dodge(level),
			Current: level == currentLevel,
		})
	}
	for _, w := range e.Weapons(true, s.ShowAllWeapons, true) {
		sheet.Melee = append(sheet.Melee, &Melee{
			Weapon: buildWeapon(w),
			Parry:  w.ResolvedParry(nil).String(),
			Block:  w.ResolvedBlock(nil).String(),
			Reach:  w.ResolvedReach(nil).String(),
		})
	}
	for _, w := range e.Weapons(false, s.ShowAllWeapons, true) {
		sheet.Ranged = append(sheet.Ranged, &Ranged{
			Weapon:     buildWeapon(w),
			Accuracy:   w.ResolvedAccuracy(nil).String(),
			Range:      w.ResolvedRange(nil).String(true),
			RateOfFire: w.ResolvedRateOfFire(nil).String(),
			Shots:      w.ResolvedShots(nil).String(),
			Bulk:       w.ResolvedBulk(nil).String(),
			Recoil:     w.ResolvedRecoil(nil).String(),
		})
	}
	return sheet
}

func buildProfile(e *gurps.Entity) Profile {
	p := &e.Profile
	result := Profile{
		Name:         p.Name,
		Player:       p.PlayerName,
		Title:        p.Title,
		Organization: p.Organization,
		Religion:     p.Religion,
		TechLevel:    p.TechLevel,
		SizeModifier: p.AdjustedSizeModifier(),
		Age:          p.Age,
		Birthday:     p.Birthday,
		Eyes:         p.Eyes,
		Hair:         p.Hair,
		Skin:         p.Skin,
		Handedness:   p.Handedness,
		Gender:       p.Gender,
		Height:       e.SheetSettings.FormatHeight(p.Height),
		Weight:       e.SheetSettings.FormatBodyWeight(p.Weight),
	}
	if len(p.PortraitData) != 0 {
		result.Portrait = "data:" + http.DetectContentType(p.PortraitData) + ";base64," +
			base64.StdEncoding.EncodeToString(p.PortraitData)
	}
	return result
}

func addAttributes(e *gurps.Entity, sheet *Sheet) {
	for _, def := range e.SheetSettings.Attributes.List(true) {
		attr, ok := e.Attributes.Set[def.DefID]
		if !ok {
			continue
		}
		a := &Attribute{
			ID:         def.DefID,
			Name:       def.ResolveName(),
			FullName:   def.ResolveFullName(),
			Current:    attr.Current().String(),
			Maximum:    attr.Maximum().String(),
			Points:     attr.PointCost().Comma(),
			Fixed:      !hasOwnValue(def),
			Increasing: def.Increasing,
		}
		switch def.Kind(e) {
		case gurps.PrimaryAttrKind:
			sheet.Primary = append(sheet.Primary, a)
		case gurps.SecondaryAttrKind:
			sheet.Secondary = append(sheet.Secondary, a)
		case gurps.PoolAttrKind:
			if threshold := attr.CurrentThreshold(); threshold != nil {
				a.State = threshold.State
				a.StateTip = threshold.ResolveExplanation(attr)
			}
			sheet.Pools = append(sheet.Pools, a)
		}
	}
}

func skillAttributes(e *gurps.Entity) []*AttributeChoice {
	choices, _ := gurps.AttributeChoices(e, "", gurps.TenFlag, "10")
	result := make([]*AttributeChoice, len(choices))
	for i, one := range choices {
		result[i] = &AttributeChoice{ID: one.Key, Name: one.Title}
	}
	return result
}

func addLocations(e *gurps.Entity, list []*HitLocation, depth int, locations []*gurps.HitLocation) []*HitLocation {
	for _, one := range locations {
		var tooltip xbytes.InsertBuffer
		dr := one.DisplayDR(e, &tooltip)
		list = append(list, &HitLocation{
			Roll:    one.RollRange,
			Where:   one.TableName,
			Penalty: one.HitPenalty,
			DR:      dr,
			Notes:   strings.TrimSpace(tooltip.String()),
			Depth:   depth,
		})
		if one.SubTable != nil {
			list = addLocations(e, list, depth+1, one.SubTable.Locations)
		}
	}
	return list
}

func buildModifiers(list []*gurps.ConditionalModifier) []*Modifier {
	result := []*Modifier{}
	gurps.Traverse(func(one *gurps.ConditionalModifier) bool {
		m := &Modifier{
			Total:     one.Total().StringWithSign(),
			Situation: one.From,
			Group:     one.GroupName(),
			Sources:   make([]string, 0, len(one.Sources)),
		}
		for i, source := range one.Sources {
			m.Sources = append(m.Sources, one.Amounts[i].StringWithSign()+" "+source)
		}
		result = append(result, m)
		return false
	}, false, true, list...)
	return result
}

func buildWeapon(w *gurps.Weapon) Weapon {
	return Weapon{
		Name:     w.String(),
		Notes:    w.Notes(),
		Usage:    w.UsageWithReplacements(),
		Level:    w.SkillLevel(nil).String(),
		Damage:   w.Damage.ResolvedDamage(nil),
		Strength: w.ResolvedStrength(nil).String(),
	}
}

func buildTraits(e *gurps.Entity) []*Trait {
	result := []*Trait{}
	gurps.Traverse(func(t *gurps.Trait) bool {
		problem, contradiction := t.PrereqStatus()
		if problem == "" {
			problem = contradiction
		}
		trait := &Trait{
			ID:        t.TID,
			Depth:     t.Depth(),
			Container: t.Container(),
			Name:      t.String(),
			Modifiers: t.ModifierNotes(),
			Notes:     t.Notes(),
			Problem:   strings.TrimSpace(problem),
			PageRef:   t.PageRef,
			Tags:      copyTags(t.Tags),
			UserNotes: t.UserDescWithReplacements(),
			Points:    t.AdjustedPoints(nil).Comma(),
			Disabled:  t.EffectivelyDisabled(),
		}
		if !gurps.IsGranted(t) {
			trait.Fields = fieldValues(traitFields(t, &t.TraitEditData))
		}
		result = append(result, trait)
		return false
	}, false, false, e.Traits...)
	return result
}

func buildSkills(e *gurps.Entity) []*Skill {
	result := []*Skill{}
	gurps.Traverse(func(s *gurps.Skill) bool {
		skill := &Skill{
			ID:            s.TID,
			Depth:         s.Depth(),
			Container:     s.Container(),
			Name:          s.String(),
			Modifiers:     s.ModifierNotes(),
			Notes:         s.Notes(),
			Problem:       strings.TrimSpace(s.UnsatisfiedReason),
			PageRef:       s.PageRef,
			Tags:          copyTags(s.Tags),
			Level:         s.CalculateLevel(nil).LevelAsString(s.Container()),
			RelativeLevel: s.RelativeLevel(),
			Points:        s.PointsCost().Comma(),
		}
		if !s.Container() {
			difficulty := s.AdjustedDifficulty()
			skill.Difficulty = difficulty.Description(e)
		}
		if !gurps.IsGranted(s) {
			skill.Fields = fieldValues(skillFields(s, &s.SkillEditData))
		}
		result = append(result, skill)
		return false
	}, false, false, e.Skills...)
	return result
}

func buildSpells(e *gurps.Entity) []*Spell {
	result := []*Spell{}
	gurps.Traverse(func(s *gurps.Spell) bool {
		spell := &Spell{
			ID:            s.TID,
			Depth:         s.Depth(),
			Container:     s.Container(),
			Name:          s.String(),
			Modifiers:     s.ModifierNotes(),
			Notes:         joinLines(s.Notes(), s.Rituals()),
			Problem:       strings.TrimSpace(s.UnsatisfiedReason),
			PageRef:       s.PageRef,
			Tags:          copyTags(s.Tags),
			Level:         s.CalculateLevel().LevelAsString(s.Container()),
			RelativeLevel: s.RelativeLevel(),
			Points:        s.PointsCost().Comma(),
			Colleges:      copyTags(s.CollegeWithReplacements()),
		}
		if !s.Container() {
			spell.Difficulty = s.Difficulty.Description(e)
			spell.Class = s.ClassWithReplacements()
			spell.Cost = s.CastingCostWithReplacements()
			spell.Maintain = s.MaintenanceCostWithReplacements()
			spell.CastingTime = s.CastingTimeWithReplacements()
			spell.Duration = s.DurationWithReplacements()
			spell.Resist = s.ResistWithReplacements()
		}
		if !gurps.IsGranted(s) {
			spell.Fields = fieldValues(spellFields(s, &s.SpellEditData))
		}
		result = append(result, spell)
		return false
	}, false, false, e.Spells...)
	return result
}

func buildEquipment(e *gurps.Entity, list []*gurps.Equipment, carried bool) []*Equipment {
	s := e.SheetSettings
	result := []*Equipment{}
	gurps.Traverse(func(eqp *gurps.Equipment) bool {
		result = append(result, &Equipment{
			ID:             eqp.TID,
			Depth:          eqp.Depth(),
			Container:      eqp.Container(),
			Name:           eqp.String(),
			Modifiers:      eqp.ModifierNotes(),
			Notes:          eqp.Notes(),
			Problem:        strings.TrimSpace(eqp.UnsatisfiedReason),
			PageRef:        eqp.PageRef,
			Tags:           copyTags(eqp.Tags),
			Fields:         fieldValues(equipmentFields(eqp, &eqp.EquipmentEditData, carried)),
			Quantity:       eqp.Quantity.Comma(),
			Equipped:       carried && eqp.ReallyEquipped(),
			Uses:           eqp.ResolvedUses(),
			MaxUses:        eqp.ResolvedMaxUses(),
			TechLevel:      eqp.TechLevel,
			LegalityClass:  eqp.LegalityClass,
			Cost:           s.FormatEquipmentValue(eqp.AdjustedValue()),
			ExtendedCost:   s.FormatEquipmentValue(eqp.ExtendedValue()),
			Weight:         s.FormatEquipmentWeight(eqp.AdjustedWeight(false, s.DefaultWeightUnits)),
			ExtendedWeight: s.FormatEquipmentWeight(eqp.ExtendedWeight(false, s.DefaultWeightUnits)),
		})
		return false
	}, false, false, list...)
	return result
}

func buildNotes(e *gurps.Entity) []*Note {
	result := []*Note{}
	gurps.Traverse(func(n *gurps.Note) bool {
		result = append(result, &Note{
			ID:        n.TID,
			Depth:     n.Depth(),
			Container: n.Container(),
			Name:      n.String(),
			PageRef:   n.PageRef,
			Tags:      copyTags(n.Tags),
			Fields:    fieldValues(noteFields(&n.NoteEditData)),
		})
		return false
	}, false, false, e.Notes...)
	return result
}

// copyTags returns a copy that is never nil, so that it becomes an empty JSON array rather than null.
func copyTags(tags []string) []string {
	return append([]string{}, tags...)
}

func joinLines(lines ...string) string {
	return strings.Join(slices.DeleteFunc(lines, func(s string) bool { return s == "" }), "\n")
}
