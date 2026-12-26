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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/feature"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/grantadjust"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/toolbox/v3/check"
)

// game is a character that is being edited.
type game struct {
	c      check.Checker
	t      *testing.T
	engine *sheet.Engine
	sheet  *sheet.Sheet
	ids    map[string]string
	// library is the directory withLibrary makes.
	library string
	data    []byte
}

func newGame(t *testing.T) *game {
	t.Helper()
	c := check.New(t)
	e := gurps.NewEntity()
	e.Traits = nil
	group := gurps.NewTrait(e, nil, true)
	group.Name = "Group"
	luck := gurps.NewTrait(e, group, false)
	luck.Name = "Luck"
	luck.BasePoints = fxp.Ten
	limited := gurps.NewTraitModifier(e, nil, false)
	limited.Name = "Limited"
	limited.CostAdj = "-50%"
	limited.Disabled = true
	luck.Modifiers = []*gurps.TraitModifier{limited}
	group.Children = []*gurps.Trait{luck}
	talent := gurps.NewTrait(e, nil, false)
	talent.Name = "Talent"
	talent.CanLevel = true
	talent.PointsPerLevel = fxp.Five
	talent.Levels = fxp.Two
	e.Traits = []*gurps.Trait{group, talent}
	sword := gurps.NewSkill(e, nil, false)
	sword.Name = "Sword"
	stealth := gurps.NewSkill(e, nil, false)
	stealth.Name = "Stealth"
	e.Skills = []*gurps.Skill{sword, stealth}
	light := gurps.NewSpell(e, nil, false)
	light.Name = "Light"
	e.Spells = []*gurps.Spell{light}
	bag := gurps.NewEquipment(e, nil, true)
	bag.Name = "Bag"
	arrows := gurps.NewEquipment(e, bag, false)
	arrows.Name = "Arrows"
	arrows.Quantity = fxp.FromInteger(20)
	arrows.MaxUses = 5
	arrows.Uses = 5
	bag.Children = []*gurps.Equipment{arrows}
	e.CarriedEquipment = []*gurps.Equipment{bag}
	horse := gurps.NewEquipment(e, nil, false)
	horse.Name = "Horse"
	horse.Equipped = false
	e.OtherEquipment = []*gurps.Equipment{horse}
	note := gurps.NewNote(e, nil, false)
	note.MarkDown = "Note"
	e.Notes = []*gurps.Note{note}
	path := filepath.Join(t.TempDir(), "x.gcs")
	c.NoError(e.Save(path))
	data, err := os.ReadFile(path)
	c.NoError(err)
	g := &game{c: c, t: t, engine: newEngine(t, time.Minute, 0), data: data, ids: map[string]string{
		"Group": string(group.TID), "Luck": string(luck.TID), "Limited": string(limited.TID),
		"Talent": string(talent.TID), "Sword": string(sword.TID), "Stealth": string(stealth.TID),
		"Light": string(light.TID), "Bag": string(bag.TID), "Arrows": string(arrows.TID),
		"Horse": string(horse.TID), "Note": string(note.TID),
	}}
	g.sheet, err = g.engine.Load(t.Context(), data)
	c.NoError(err)
	return g
}

// saved returns a directory with the character as x.gcs.
func (g *game) saved() string {
	dir := g.t.TempDir()
	g.c.NoError(os.WriteFile(filepath.Join(dir, "x.gcs"), g.data, 0o600))
	return dir
}

// change replaces every $Name in the edit with the item's ID.
func (g *game) change(edit string) []byte {
	for name, id := range g.ids {
		edit = strings.ReplaceAll(edit, "$"+name, id)
	}
	return []byte(edit)
}

// edit makes an edit that must succeed, and checks that the file it results in loads as the sheet it returned.
func (g *game) edit(edit string) {
	g.t.Helper()
	result, data, err := g.engine.Edit(g.t.Context(), g.data, g.change(edit))
	g.c.NoError(err, edit)
	g.c.NotNil(data, edit)
	g.sheet, g.data = result, data
	loaded, err := g.engine.Load(g.t.Context(), data)
	g.c.NoError(err, edit)
	g.c.Equal(toJSON(g.c, loaded), toJSON(g.c, result), edit)
}

func (g *game) rejects(code, field, edit string) {
	g.t.Helper()
	_, data, err := g.engine.Edit(g.t.Context(), g.data, g.change(edit))
	rejected, ok := errors.AsType[*sheet.EditError](err)
	g.c.True(ok, edit, err)
	g.c.Equal(code, rejected.Code, edit)
	g.c.Equal(field, rejected.Field, edit)
	g.c.Nil(data, edit)
}

func (g *game) pool(id string) *sheet.Attribute {
	for _, one := range g.sheet.Pools {
		if one.ID == id {
			return one
		}
	}
	g.t.Fatal("no pool", id)
	return nil
}

func toJSON(c check.Checker, value any) string {
	data, err := json.Marshal(value)
	c.NoError(err)
	return string(data)
}

func outline[T any](list []T, item func(one T) *sheet.Item) string {
	parts := make([]string, len(list))
	for i, one := range list {
		parts[i] = strings.Repeat(">", item(one).Depth) + item(one).Name
	}
	return strings.Join(parts, " ")
}

func (g *game) traits() string {
	return outline(g.sheet.Traits, func(one *sheet.Trait) *sheet.Item { return &one.Item })
}

func (g *game) skills() string {
	return outline(g.sheet.Skills, func(one *sheet.Skill) *sheet.Item { return &one.Item })
}

func (g *game) equipment() string {
	item := func(one *sheet.Equipment) *sheet.Item { return &one.Item }
	return outline(g.sheet.Carried, item) + " | " + outline(g.sheet.Other, item)
}

func TestEditPools(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"pool","id":"hp","delta":-7}`)
	g.c.Equal("3", g.pool("hp").Current)
	g.c.NotEqual("", g.pool("hp").State)
	g.edit(`{"op":"pool","id":"hp","delta":-7}`)
	g.c.Equal("-4", g.pool("hp").Current)
	g.edit(`{"op":"pool","id":"hp","delta":100}`)
	g.c.Equal("10", g.pool("hp").Current)
	g.edit(`{"op":"pool","id":"fp","value":"2"}`)
	g.c.Equal("2", g.pool("fp").Current)
	g.rejects("bad_number", "", `{"op":"pool","id":"hp","value":"11"}`)
	g.rejects("bad_number", "", `{"op":"pool","id":"hp","value":"many"}`)
	g.rejects("bad_edit", "", `{"op":"pool","id":"st","delta":-1}`)
	g.rejects("gone", "", `{"op":"pool","id":"nothing","delta":-1}`)
	g.edit(`{"op":"attribute","id":"hp","value":"12"}`)
	g.c.Equal("12", g.pool("hp").Maximum)
	g.c.Equal("4", g.pool("hp").Points)
}

func TestEditAttributes(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"attribute","id":"st","value":"12"}`)
	g.c.Equal("12", g.sheet.Primary[0].Current)
	g.c.Equal("20", g.sheet.Points.Attributes)
	g.c.Equal("12", g.pool("hp").Current)
	g.edit(`{"op":"attribute","id":"basic_speed","value":"5,25"}`)
	for _, one := range g.sheet.Secondary {
		if one.ID == "basic_speed" {
			g.c.Equal("5.25", one.Current)
			g.c.False(one.Fixed)
		}
	}
	g.rejects("bad_edit", "", `{"op":"attribute","id":"st"}`)
	g.rejects("bad_number", "", `{"op":"attribute","id":"st","value":"1e30"}`)
}

func TestEditProfileAndPoints(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"profile","fields":{"name":"Řehoř","height":"1,8 m","weight":"80 kg","sizeModifier":"1"}}`)
	g.c.Equal("Řehoř", g.sheet.Profile.Name)
	g.c.NotEqual("", g.sheet.Profile.Height)
	g.c.Equal(1, g.sheet.Profile.SizeModifier)
	g.edit(`{"op":"profile","fields":{"height":""}}`)
	g.rejects("bad_length", "height", `{"op":"profile","fields":{"height":"tall"}}`)
	g.rejects("bad_weight", "weight", `{"op":"profile","fields":{"weight":"-5 kg"}}`)
	g.rejects("bad_edit", "portrait", `{"op":"profile","fields":{"portrait":"x"}}`)
	g.edit(`{"op":"points","value":"5","reason":"Drak"}`)
	g.c.Equal("155", g.sheet.Points.Total)
	g.c.Equal("+5", g.sheet.PointsRecord[0].Points)
	g.c.Equal("Drak", g.sheet.PointsRecord[0].Reason)
	g.c.Equal(2, len(g.sheet.PointsRecord))
}

func TestEditTraits(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"edit","list":"traits","id":"$Luck","fields":{"modifiers":{"$Limited":true}}}`)
	g.c.Equal("5", g.sheet.Traits[1].Points)
	g.c.Contains(g.sheet.Traits[1].Modifiers, "Limited")
	g.edit(`{"op":"adjust","list":"traits","id":"$Talent","field":"levels","delta":2}`)
	g.c.Equal("20", g.sheet.Traits[2].Points)
	g.edit(`{"op":"adjust","list":"traits","id":"$Talent","field":"levels","delta":-9}`)
	g.c.Equal("0", g.sheet.Traits[2].Points)
	g.edit(`{"op":"edit","list":"traits","id":"$Talent","fields":{"name":"Gift","tags":"B, A","selfControl":12,"disabled":true}}`)
	g.c.Equal([]string{"A", "B"}, g.sheet.Traits[2].Tags)
	g.c.True(g.sheet.Traits[2].Disabled)
	g.rejects("bad_edit", "levels", `{"op":"adjust","list":"traits","id":"$Luck","field":"levels","delta":1}`)
	g.rejects("bad_edit", "selfControl", `{"op":"edit","list":"traits","id":"$Luck","fields":{"selfControl":5}}`)
	g.rejects("bad_edit", "basePoints", `{"op":"edit","list":"traits","id":"$Group","fields":{"basePoints":"5"}}`)
	g.rejects("gone", "", `{"op":"edit","list":"traits","id":"$Luck","fields":{"modifiers":{"x":true}}}`)
	g.rejects("gone", "", `{"op":"delete","list":"traits","id":"$Sword"}`)
}

func TestEditSkillsAndSpells(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"adjust","list":"skills","id":"$Sword","field":"points","delta":3}`)
	g.c.Equal("4", g.sheet.Skills[0].Points)
	g.c.Equal("11", g.sheet.Skills[0].Level)
	g.edit(`{"op":"edit","list":"skills","id":"$Sword","fields":{"attribute":"iq","difficulty":"h","points":"2","techLevel":"3"}}`)
	g.c.Equal("IQ/H", g.sheet.Skills[0].Difficulty)
	g.c.Equal("9", g.sheet.Skills[0].Level)
	g.edit(`{"op":"edit","list":"spells","id":"$Light","fields":{"colleges":"Light, Air","cost":"1","points":"4"}}`)
	g.c.Equal([]string{"Air", "Light"}, g.sheet.Spells[0].Colleges)
	g.c.Equal("4", g.sheet.Spells[0].Points)
	g.rejects("bad_number", "points", `{"op":"edit","list":"skills","id":"$Sword","fields":{"points":"-1"}}`)
	g.rejects("bad_edit", "attribute", `{"op":"edit","list":"skills","id":"$Sword","fields":{"attribute":"luck"}}`)
	g.rejects("bad_edit", "difficulty", `{"op":"edit","list":"skills","id":"$Sword","fields":{"difficulty":"x"}}`)
}

func TestEditEquipment(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"adjust","list":"carried","id":"$Arrows","field":"uses","delta":-2}`)
	g.c.Equal(3, g.sheet.Carried[1].Uses)
	g.edit(`{"op":"adjust","list":"carried","id":"$Arrows","field":"quantity","delta":-30}`)
	g.c.Equal("0", g.sheet.Carried[1].Quantity)
	g.edit(`{"op":"edit","list":"carried","id":"$Arrows","fields":{"quantity":"1,000","value":"1,5","weight":"0,5 kg","equipped":false}}`)
	g.c.Equal("1,000", g.sheet.Carried[1].Quantity)
	g.c.Equal("1.5", g.sheet.Carried[1].Cost)
	g.c.Equal("1,500", g.sheet.Carried[1].ExtendedCost)
	g.c.Equal("1 lb", g.sheet.Carried[1].Weight)
	g.c.False(g.sheet.Carried[1].Equipped)
	g.edit(`{"op":"edit","list":"other","id":"$Horse","fields":{"value":"2*600"}}`)
	g.c.Equal("1,200", g.sheet.Other[0].Cost)
	g.rejects("bad_value", "value", `{"op":"edit","list":"other","id":"$Horse","fields":{"value":"a lot"}}`)
	g.rejects("bad_weight", "weight", `{"op":"add","list":"carried","parent":"$Bag","fields":{"name":"X","weight":"a lot"}}`)
	g.rejects("bad_edit", "equipped", `{"op":"edit","list":"other","id":"$Horse","fields":{"equipped":true}}`)
}

func TestNumbersWithCommas(t *testing.T) {
	g := newGame(t)
	set := func(field, value string) string {
		return fmt.Sprintf(`{"op":"edit","list":"other","id":"$Horse","fields":{%q:%q}}`, field, value)
	}
	for _, one := range []struct{ value, cost string }{
		{"1,5 + 2,5", "4"},
		{",5", "0.5"},
		{"1,234.5", "1,234.5"},
		{"1,234,567", "1,234,567"},
		{"0,125", "0.125"},
		{"Math.max(1,5)", "5"},
	} {
		g.edit(set("value", one.value))
		g.c.Equal(one.cost, g.sheet.Other[0].Cost, one.value)
	}
	g.edit(set("weight", ",5 kg"))
	g.c.Equal("1 lb", g.sheet.Other[0].Weight)
	g.rejects("bad_value", "value", set("value", "1,5,5"))
	g.rejects("bad_weight", "weight", set("weight", "1.5,5 lb"))
	g.rejects("bad_number", "quantity", set("quantity", "1,2,3"))
	g.edit(`{"op":"profile","fields":{"height":"5'10,5\""}}`)
	g.c.Equal(`5'10.5"`, g.sheet.Profile.Height)
	g.rejects("bad_length", "height", `{"op":"profile","fields":{"height":"1,8,5 m"}}`)
}

func TestTechLevelCanBeRemoved(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"edit","list":"skills","id":"$Sword","fields":{"techLevel":"3"}}`)
	g.c.Equal("Sword/TL3", g.sheet.Skills[0].Name)
	g.edit(`{"op":"edit","list":"skills","id":"$Sword","fields":{"techLevel":""}}`)
	g.c.Equal("Sword", g.sheet.Skills[0].Name)
}

func TestModifierChoices(t *testing.T) {
	c := check.New(t)
	e := gurps.NewEntity()
	trait := gurps.NewTrait(e, nil, false)
	trait.Name = "Trait"
	trait.BasePoints = fxp.Ten
	pick := gurps.NewTraitModifierChoice(e, nil)
	ids := map[string]string{"Trait": string(trait.TID)}
	for i, name := range []string{"A", "B"} {
		one := gurps.NewTraitModifier(e, pick, false)
		one.Name = name
		one.CostAdj = fmt.Sprintf("+%d0%%", i+1)
		one.Disabled = i > 0
		pick.Children = append(pick.Children, one)
		ids[name] = string(one.TID)
	}
	trait.Modifiers = []*gurps.TraitModifier{pick}
	e.Traits = []*gurps.Trait{trait}
	path := filepath.Join(t.TempDir(), "x.gcs")
	c.NoError(e.Save(path))
	data, err := os.ReadFile(path)
	c.NoError(err)
	g := &game{c: c, t: t, engine: newEngine(t, time.Minute, 0), data: data, ids: ids}
	g.edit(`{"op":"edit","list":"traits","id":"$Trait","fields":{"modifiers":{"$B":true}}}`)
	g.c.Equal("12", g.sheet.Traits[0].Points)
	g.edit(`{"op":"edit","list":"traits","id":"$Trait","fields":{"modifiers":{"$A":true,"$B":false}}}`)
	g.c.Equal("11", g.sheet.Traits[0].Points)
	g.edit(`{"op":"edit","list":"traits","id":"$Trait","fields":{"name":"X","modifiers":{"$A":false}}}`)
	g.c.Equal("11", g.sheet.Traits[0].Points)
}

// TestItemsWithoutIDs edits a file of a version whose items had other IDs, which loading replaces.
func TestItemsWithoutIDs(t *testing.T) {
	g := newGame(t)
	for name, id := range g.ids {
		if name != "Bag" && name != "Group" { // The IDs also tell which items are containers
			g.data = bytes.ReplaceAll(g.data, []byte(id), []byte("00000000-0000-0000-0000-0000000"+name))
		}
	}
	var err error
	g.sheet, err = g.engine.Load(t.Context(), g.data)
	g.c.NoError(err)
	g.ids = map[string]string{"Sword": string(g.sheet.Skills[0].ID), "Arrows": string(g.sheet.Carried[1].ID)}
	g.c.NotEqual(g.ids["Sword"], string(g.sheet.Skills[1].ID))
	g.edit(`{"op":"adjust","list":"skills","id":"$Sword","field":"points","delta":1}`)
	g.edit(`{"op":"adjust","list":"carried","id":"$Arrows","field":"uses","delta":-1}`)
	g.c.Equal(4, g.sheet.Carried[1].Uses)
}

func TestEditStructure(t *testing.T) {
	g := newGame(t)
	g.edit(`{"op":"add","list":"traits","parent":"$Group","fields":{"name":"New","basePoints":"3"}}`)
	g.c.Equal("Group >Luck >New Talent 2", g.traits())
	g.edit(`{"op":"shift","list":"traits","id":"$Luck","delta":1}`)
	g.c.Equal("Group >New >Luck Talent 2", g.traits())
	g.edit(`{"op":"move","list":"traits","id":"$Luck"}`)
	g.c.Equal("Group >New Talent 2 Luck", g.traits())
	g.edit(`{"op":"delete","list":"traits","id":"$Group"}`)
	g.c.Equal("Talent 2 Luck", g.traits())
	g.edit(`{"op":"shift","list":"skills","id":"$Stealth","delta":-5}`)
	g.c.Equal("Stealth Sword", g.skills())
	g.edit(`{"op":"add","list":"skills","container":true,"fields":{"name":"Fight"}}`)
	g.ids["Fight"] = string(g.sheet.Skills[2].ID)
	g.edit(`{"op":"move","list":"skills","id":"$Sword","parent":"$Fight"}`)
	g.c.Equal("Stealth Fight >Sword", g.skills())
	g.edit(`{"op":"move","list":"other","id":"$Horse","to":"carried","parent":"$Bag"}`)
	g.c.Equal("Bag >Arrows >Horse | ", g.equipment())
	g.c.True(g.sheet.Carried[2].Equipped)
	g.edit(`{"op":"move","list":"carried","id":"$Bag","to":"other"}`)
	g.c.Equal(" | Bag >Arrows >Horse", g.equipment())
	g.edit(`{"op":"add","list":"spells","fields":{"name":"Fire"}}`)
	g.edit(`{"op":"add","list":"notes","fields":{"text":"*New*"}}`)
	g.c.Equal("*New*", g.sheet.Notes[1].Name)
	g.edit(`{"op":"edit","list":"notes","id":"$Note","fields":{"text":"Changed"}}`)
	g.c.Equal("Changed", g.sheet.Notes[0].Name)
	g.rejects("bad_edit", "", `{"op":"move","list":"other","id":"$Bag","parent":"$Bag"}`)
	g.rejects("bad_edit", "", `{"op":"move","list":"skills","id":"$Sword","to":"traits"}`)
	g.rejects("bad_edit", "", `{"op":"move","list":"skills","id":"$Sword","parent":"$Stealth"}`)
	g.rejects("gone", "", `{"op":"add","list":"traits","parent":"$Group","fields":{"name":"X"}}`)
	g.rejects("bad_edit", "", `{"op":"explode","list":"traits","id":"$Luck"}`)
	g.rejects("bad_edit", "", `{"op":"add","list":"weapons"}`)
	g.rejects("bad_edit", "", `[]`)
}

func TestEditWithoutEffectKeepsTheFile(t *testing.T) {
	g := newGame(t)
	for _, one := range []string{
		`{"op":"pool","id":"hp","delta":5}`,
		`{"op":"shift","list":"traits","id":"$Group","delta":-1}`,
		`{"op":"edit","list":"traits","id":"$Luck","fields":{"name":"Luck"}}`,
	} {
		s, data, err := g.engine.Edit(t.Context(), g.data, g.change(one))
		g.c.NoError(err, one)
		g.c.Nil(data, one)
		g.c.Equal(toJSON(g.c, g.sheet), toJSON(g.c, s), one)
	}
}

// TestFieldsCanBeSentBack guards that the client can start from the values the sheet gives it.
func TestFieldsCanBeSentBack(t *testing.T) {
	g := newGame(t)
	send := func(list string, item *sheet.Item) {
		delete(item.Fields, "modifiers")
		one := fmt.Sprintf(`{"op":"edit","list":%q,"id":%q,"fields":%s}`, list, item.ID, toJSON(g.c, item.Fields))
		_, data, err := g.engine.Edit(t.Context(), g.data, []byte(one))
		g.c.NoError(err, one)
		g.c.Nil(data, one)
	}
	for _, one := range g.sheet.Traits {
		send("traits", &one.Item)
	}
	for _, one := range g.sheet.Skills {
		send("skills", &one.Item)
	}
	for _, one := range g.sheet.Spells {
		send("spells", &one.Item)
	}
	for _, one := range g.sheet.Carried {
		send("carried", &one.Item)
	}
	for _, one := range g.sheet.Other {
		send("other", &one.Item)
	}
	for _, one := range g.sheet.Notes {
		send("notes", &one.Item)
	}
}

// TestGrantedItems covers a skill that a trait puts on the sheet, which only goes with that trait.
func TestGrantedItems(t *testing.T) {
	g := newGame(t)
	e, err := gurps.NewEntityFromFile(os.DirFS(g.saved()), "x.gcs")
	g.c.NoError(err)
	flight := gurps.NewSkill(nil, nil, false)
	flight.Name = "Flight"
	grant := gurps.NewGrant(feature.GrantSkill)
	grant.Skill = flight
	grant.Adjust = grantadjust.AddLevels
	grant.Amount = fxp.Two
	e.Traits[1].Features = gurps.Features{grant}
	dir := t.TempDir()
	g.c.NoError(e.Save(filepath.Join(dir, "x.gcs")))
	g.data, err = os.ReadFile(filepath.Join(dir, "x.gcs"))
	g.c.NoError(err)
	g.sheet, err = g.engine.Load(t.Context(), g.data)
	g.c.NoError(err)
	g.c.Equal("Sword Stealth Flight", g.skills())
	g.c.Nil(g.sheet.Skills[2].Fields)
	g.c.NotNil(g.sheet.Skills[1].Fields)
	g.ids["Flight"] = string(g.sheet.Skills[2].ID)
	for _, one := range []string{
		`"op":"delete"`, `"op":"shift","delta":-1`, `"op":"move"`, `"op":"adjust","field":"points","delta":1`,
		`"op":"edit","fields":{"name":"x"}`,
	} {
		g.rejects("read_only", "", `{"list":"skills","id":"$Flight",`+one+`}`)
	}
	g.edit(`{"op":"delete","list":"traits","id":"$Talent"}`)
	g.c.Equal("Sword Stealth", g.skills())
}

func TestEditStopsHostileScripts(t *testing.T) {
	g := newGame(t)
	engine := newEngine(t, 3*time.Second, 0)
	_, data, err := engine.Edit(t.Context(), g.data, []byte(`{"op":"add","list":"notes","fields":{"text":"<script>/^(?=a)(a+)+$/.test('`+
		strings.Repeat("a", 40)+`!')</script>"}}`))
	g.c.True(errors.Is(err, sheet.ErrTooCostly), err)
	g.c.Nil(data)
}

func TestNew(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	s, data, err := engine.New(t.Context(), "Řehoř", "Jana", "100", "Začátek")
	c.NoError(err)
	c.Equal("Řehoř", s.Profile.Name)
	c.Equal("Jana", s.Profile.Player)
	c.Equal("", s.Profile.Hair)
	c.Equal("100", s.Points.Total)
	c.Equal("Začátek", s.PointsRecord[0].Reason)
	loaded, err := engine.Load(t.Context(), data)
	c.NoError(err)
	c.Equal(toJSON(c, loaded), toJSON(c, s))
	_, _, err = engine.New(t.Context(), "", "", "x", "")
	rejected, ok := errors.AsType[*sheet.EditError](err)
	c.True(ok, err)
	c.Equal("points", rejected.Field)
}
