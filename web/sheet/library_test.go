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
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/nameable"
	"github.com/richardwilkes/gcs/v5/web/sheet"
)

// withLibrary gives the game a library. The items of its files are known to edits by their names.
func (g *game) withLibrary() {
	dir := g.t.TempDir()
	g.library = dir
	enemy := gurps.NewTrait(nil, nil, false)
	enemy.Name = "Enemy (@who@)"
	enemy.BasePoints = -fxp.Ten
	enemy.Nameables = map[string]nameable.Detail{"who": {Label: "Who", Options: []string{"Orc", "Elf"}, NotBlank: true}}
	hunted := gurps.NewTraitModifier(nil, nil, false)
	hunted.Name = "Hunted in @Place@"
	hunted.Disabled = true
	hunted.SetTarget(enemy)
	enemy.Modifiers = []*gurps.TraitModifier{hunted}
	pack := gurps.NewTrait(nil, nil, true)
	pack.Name = "Pack"
	inner := gurps.NewTrait(nil, pack, false)
	inner.Name = "Phobia (@Fear@)"
	plain := gurps.NewTrait(nil, pack, false)
	plain.Name = "Plain"
	pack.Children = []*gurps.Trait{inner, plain}
	choosy := gurps.NewTrait(nil, nil, false)
	choosy.Name = "Choosy"
	choice := gurps.NewTraitModifierChoice(nil, nil)
	for _, name := range []string{"Left", "Right"} {
		one := gurps.NewTraitModifier(nil, choice, false)
		one.Name = name
		one.Disabled = true
		choice.Children = append(choice.Children, one)
		g.ids[name] = string(one.TID)
	}
	choosy.Modifiers = []*gurps.TraitModifier{choice}
	g.c.NoError(gurps.SaveTraits([]*gurps.Trait{enemy, pack, choosy}, filepath.Join(dir, "Book.adq")))
	sailing := gurps.NewSkill(nil, nil, false)
	sailing.Name = "Sailing"
	empty := ""
	sailing.TechLevel = &empty
	sailing.Points = fxp.Two
	g.c.NoError(gurps.SaveSkills([]*gurps.Skill{sailing}, filepath.Join(dir, "Book.skl")))
	lamp := gurps.NewEquipment(nil, nil, false)
	lamp.Name = "Lamp"
	lamp.BaseValue = "20"
	odd := gurps.NewEquipment(nil, nil, false)
	odd.Name = "Odd"
	odd.BaseValue = "5 * @size@"
	g.c.NoError(gurps.SaveEquipment([]*gurps.Equipment{lamp, odd}, filepath.Join(dir, "Book.eqp")))
	maps.Copy(g.ids, map[string]string{
		"Enemy": string(enemy.TID), "Hunted": string(hunted.TID), "Pack": string(pack.TID), "Phobia": string(inner.TID),
		"Choosy": string(choosy.TID), "Sailing": string(sailing.TID), "Lamp": string(lamp.TID),
	})
	g.engine = sheet.NewEngine(g.t.TempDir(), dir, time.Minute, 0)
	g.t.Cleanup(g.engine.Close)
}

func (g *game) parts(edit string) []*sheet.Part {
	parts, err := g.engine.Parts(g.t.Context(), g.data, g.change(edit))
	g.c.NoError(err)
	return parts
}

func TestLibraryLists(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	items, err := g.engine.Library(t.Context())
	g.c.NoError(err)
	found := make(map[string]*sheet.LibraryItem)
	for _, one := range items {
		found[one.Name] = one
	}
	g.c.Equal(8, len(found))
	g.c.Equal("carried", found["Lamp"].List)
	g.c.Equal("20", found["Lamp"].Value)
	g.c.Equal("", found["Odd"].Value)
	g.c.Equal("Pack", found["Plain"].Group)
	g.c.Equal("Book.adq", found["Plain"].File)
	g.c.Equal("-10", found["Enemy (@who@)"].Points)
	g.c.Equal("DX/A", found["Sailing/TL"].Difficulty)
}

func TestTakeAsksAndAnswers(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	parts := g.parts(`{"op":"take","list":"traits","file":"Book.adq","id":"$Enemy"}`)
	g.c.Equal(1, len(parts))
	g.c.Equal(1, len(parts[0].Questions))
	g.c.Equal(&sheet.Question{Key: "who", Label: "Who", Options: []string{"Orc", "Elf"}, Required: true}, parts[0].Questions[0])

	parts = g.parts(`{"op":"take","list":"traits","file":"Book.adq","id":"$Enemy",
		"answers":{"$Enemy":{"fields":{"modifiers":{"$Hunted":true}}}}}`)
	g.c.Equal(2, len(parts[0].Questions))
	g.c.Equal("Place", parts[0].Questions[0].Label)

	g.edit(`{"op":"take","list":"traits","parent":"$Group","file":"Book.adq","id":"$Enemy",
		"answers":{"$Enemy":{"fields":{"modifiers":{"$Hunted":true}},"names":{"who":"Elf","Place":"Brno"}}}}`)
	taken := g.sheet.Traits[2]
	g.c.Equal("Enemy (Elf)", taken.Name)
	g.c.Equal(1, taken.Depth)
	g.c.Contains(taken.Modifiers, "Hunted in Brno")
	g.c.NotEqual(g.ids["Enemy"], string(taken.ID))

	// The desktop application must recognize where it is from.
	var file struct {
		Traits []struct {
			Children []struct {
				Source gurps.Source `json:"source"`
			} `json:"children"`
		} `json:"traits"`
	}
	g.c.NoError(json.Unmarshal(g.data, &file))
	source := file.Traits[0].Children[1].Source
	g.c.Equal("richardwilkes/gcs_master_library", source.Library)
	g.c.Equal("Book.adq", source.Path)
	g.c.Equal(g.ids["Enemy"], string(source.TID))
}

func TestTakeGroup(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	take := `{"op":"take","list":"traits","file":"Book.adq","id":"$Pack","answers":{"$Phobia":{"names":{"Fear":"Cats"}}}}`
	parts := g.parts(take)
	g.c.Equal(2, len(parts)) // Nothing is to be decided about the other one
	g.c.Equal("Phobia (Cats)", parts[1].Name)
	count := len(g.sheet.Traits)
	g.edit(take)
	g.c.Equal(count+3, len(g.sheet.Traits))
	g.c.Equal("Phobia (Cats)", g.sheet.Traits[count+1].Name)
	// The library itself is unchanged.
	g.c.Equal("Phobia (@Fear@)", g.parts(`{"op":"take","list":"traits","file":"Book.adq","id":"$Pack"}`)[1].Name)
}

func TestTakeNeedsMandatoryChoice(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	g.rejects(sheet.CodeUndecided, "modifiers", `{"op":"take","list":"traits","file":"Book.adq","id":"$Choosy"}`)
	g.edit(`{"op":"take","list":"traits","file":"Book.adq","id":"$Choosy",
		"answers":{"$Choosy":{"fields":{"modifiers":{"$Left":true}}}}}`)
	g.c.Equal("Left", g.sheet.Traits[len(g.sheet.Traits)-1].Modifiers)
}

func TestTakeSkillTwiceAddsPoints(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	take := `{"op":"take","list":"skills","file":"Book.skl","id":"$Sailing"}`
	g.edit(take)
	count := len(g.sheet.Skills)
	taken := g.sheet.Skills[count-1]
	g.c.Equal("Sailing/TL"+g.sheet.Profile.TechLevel, taken.Name)
	g.c.Equal("2", taken.Points)
	g.edit(take)
	g.c.Equal(count, len(g.sheet.Skills))
	g.c.Equal("4", g.sheet.Skills[count-1].Points)
}

func TestTakeEquipment(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	g.edit(`{"op":"take","list":"carried","parent":"$Bag","file":"Book.eqp","id":"$Lamp",
		"answers":{"$Lamp":{"fields":{"quantity":"3"}}}}`)
	lamp := g.sheet.Carried[2]
	g.c.Equal("Lamp", lamp.Name)
	g.c.Equal("3", lamp.Quantity)
	g.c.True(lamp.Equipped)
	g.edit(`{"op":"take","list":"other","file":"Book.eqp","id":"$Lamp"}`)
	g.c.Equal("Lamp", g.sheet.Other[1].Name)
}

func TestTakeRejectsWhatIsNotInTheLibrary(t *testing.T) {
	g := newGame(t)
	g.withLibrary()
	for _, edit := range []string{
		`{"op":"take","list":"traits","file":"Book.adq","id":"x"}`,
		`{"op":"take","list":"traits","file":"None.adq","id":"$Enemy"}`,
		`{"op":"take","list":"skills","file":"Book.adq","id":"$Enemy"}`,
		`{"op":"take","list":"traits","file":"../Book.adq","id":"$Enemy"}`,
		`{"op":"take","list":"traits","file":"/etc/passwd","id":"$Enemy"}`,
	} {
		g.rejects(sheet.CodeNotInLibrary, "", edit)
	}
	g.rejects(sheet.CodeGone, "", `{"op":"take","list":"traits","parent":"x","file":"Book.adq","id":"$Enemy"}`)
	g.rejects(sheet.CodeBadNumber, "quantity", `{"op":"take","list":"carried","file":"Book.eqp","id":"$Lamp",
		"answers":{"$Lamp":{"fields":{"quantity":"many"}}}}`)
}
