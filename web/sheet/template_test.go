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
	"path/filepath"
	"testing"

	"github.com/richardwilkes/gcs/v5/model/criteria"
	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/container"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/picker"
	"github.com/richardwilkes/gcs/v5/web/sheet"
)

// withTemplate gives the game a library with one template, whose items are known to edits by their names.
func (g *game) withTemplate() {
	g.withLibrary()
	trait := func(parent *gurps.Trait, name string, points int) *gurps.Trait {
		one := gurps.NewTrait(nil, parent, points == 0)
		one.Name = name
		one.BasePoints = fxp.FromInteger(points)
		if parent != nil {
			parent.Children = append(parent.Children, one)
		}
		g.ids[name] = string(one.TID)
		return one
	}
	race := trait(nil, "Dwarf", 0)
	race.ContainerType = container.Ancestry
	trait(race, "Darkvision", 25)
	advantages := trait(nil, "Advantages", 0)
	choice := trait(advantages, "Choice", 0)
	choice.TemplatePicker.Qualifier.Compare = criteria.EqualsNumber
	choice.TemplatePicker.Type = picker.Points
	choice.TemplatePicker.Qualifier.Qualifier = fxp.FromInteger(30)
	trait(choice, "Fit", 5)
	trait(choice, "Fortune", 15)
	nested := trait(choice, "Nested", 0)
	nested.TemplatePicker.Qualifier.Compare = criteria.EqualsNumber
	nested.TemplatePicker.Type = picker.Count
	nested.TemplatePicker.Qualifier.Qualifier = fxp.One
	trait(nested, "Charm", 10)
	trait(nested, "Foe of @Whom@", 15)
	sailing := gurps.NewSkill(nil, nil, false)
	sailing.Name = "Climbing"
	sailing.Points = fxp.Two
	g.ids["Climbing"] = string(sailing.TID)
	template := gurps.NewTemplate()
	template.LocalNotes = "For miners"
	template.Traits = []*gurps.Trait{race, advantages}
	template.Skills = []*gurps.Skill{sailing}
	g.c.NoError(template.Save(filepath.Join(g.library, "Miner.gct")))
}

func (g *game) template(edit string) *sheet.Template {
	template, err := g.engine.Template(g.t.Context(), g.data, g.change(edit))
	g.c.NoError(err)
	return template
}

func TestTemplateListed(t *testing.T) {
	g := newGame(t)
	g.withTemplate()
	items, err := g.engine.Library(t.Context())
	g.c.NoError(err)
	last := items[len(items)-1]
	g.c.Equal("Miner", last.Name)
	g.c.Equal("templates", last.List)
}

func TestTemplateChoices(t *testing.T) {
	g := newGame(t)
	g.withTemplate()
	view := g.template(`{"op":"template","file":"Miner.gct"}`)
	g.c.Equal("Miner", view.Name)
	g.c.Equal("For miners", view.Notes)
	g.c.Equal(1, view.Unmet)
	g.c.Equal("57", view.Points) // What the choice asks for counts until it is made
	g.c.Equal(2, len(view.Sections))
	choice := view.Sections[0].Rows[1].Children[0]
	g.c.Equal(&sheet.TemplateChoice{Kind: "points", Compare: "is", Target: "30", Total: "0"}, choice.Choice)
	g.c.Equal(3, len(choice.Children))
	g.c.Equal(0, len(choice.Children[2].Children)) // Not picked, so there is nothing to choose from it

	view = g.template(`{"op":"template","file":"Miner.gct","picks":["$Fortune","$Nested"]}`)
	g.c.Equal(1, view.Unmet) // The outer one may still come to what it asks for
	choice = view.Sections[0].Rows[1].Children[0]
	g.c.Equal("25~30", choice.Choice.Total)
	g.c.Equal(2, len(choice.Children[2].Children))

	view = g.template(`{"op":"template","file":"Miner.gct","picks":["$Fortune","$Nested","$Foe of @Whom@"]}`)
	g.c.Equal(0, view.Unmet)
	g.c.Equal("Whom", view.Sections[0].Rows[1].Children[0].Children[2].Children[1].Part.Questions[0].Key)
}

func TestTemplateApplied(t *testing.T) {
	g := newGame(t)
	g.withTemplate()
	g.rejects(sheet.CodeUnmet, "", `{"op":"template","file":"Miner.gct","picks":["$Fortune"]}`)
	g.rejects(sheet.CodeNotInLibrary, "", `{"op":"template","file":"Book.adq"}`)
	g.rejects(sheet.CodeNotInLibrary, "", `{"op":"template","file":"../Miner.gct"}`)
	before := len(g.sheet.Traits)
	apply := `{"op":"template","file":"Miner.gct","picks":["$Fortune","$Nested","$Foe of @Whom@"],"replaceAncestry":true,
		"answers":{"$Foe of @Whom@":{"names":{"Whom":"Orcs"}}}}`
	g.edit(apply)
	names := make([]string, 0, len(g.sheet.Traits)-before)
	for _, one := range g.sheet.Traits[before:] {
		names = append(names, one.Name)
	}
	g.c.Equal([]string{"Dwarf", "Darkvision", "Advantages", "Fortune", "Foe of Orcs"}, names)
	skills := len(g.sheet.Skills)
	g.c.Equal("2", g.sheet.Skills[skills-1].Points)

	g.c.Equal("Dwarf", g.template(apply).Ancestry)
	g.edit(apply)
	g.c.Equal(skills, len(g.sheet.Skills))
	g.c.Equal("4", g.sheet.Skills[skills-1].Points)
	g.c.True(g.sheet.Traits[before].Disabled)
	g.c.False(g.sheet.Traits[before+5].Disabled)
}

func TestTemplateLeavesOut(t *testing.T) {
	g := newGame(t)
	g.withTemplate()
	skip := `{"op":"template","file":"Miner.gct","skips":["$Choice","$Darkvision","$Climbing"]}`
	view := g.template(skip)
	g.c.Equal(0, view.Unmet)
	g.c.Equal("0", view.Points)
	g.c.True(view.Sections[0].Rows[1].Children[0].Skipped)
	before := len(g.sheet.Traits)
	skills := len(g.sheet.Skills)
	g.edit(skip)
	g.c.Equal(before+2, len(g.sheet.Traits)) // Only the containers are left
	g.c.Equal(skills, len(g.sheet.Skills))
}

func TestTemplateForced(t *testing.T) {
	g := newGame(t)
	g.withTemplate()
	before := len(g.sheet.Traits)
	g.edit(`{"op":"template","file":"Miner.gct","force":true}`)
	g.c.Equal(before+3, len(g.sheet.Traits))
}
