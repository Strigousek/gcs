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
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/richardwilkes/gcs/v5/model/criteria"
	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	traitcontainer "github.com/richardwilkes/gcs/v5/model/gurps/enums/container"
	"github.com/richardwilkes/gcs/v5/model/gurps/enums/picker"
)

// templatesExt is the extension of template files, and listTemplates the list the library puts them in.
const (
	templatesExt  = gurps.TemplatesExt
	listTemplates = "templates"
)

// opTemplate is the edit that applies a template from the library to the sheet.
const opTemplate = "template"

// Template is what applying a template to a character would do, given what has been decided so far.
type Template struct {
	Name      string             `json:"name"`
	Notes     string             `json:"notes"`
	Points    string             `json:"points"` // What it costs, as far as that is known
	Body      string             `json:"body"`   // The body type the character gets, if any
	Ancestry  string             `json:"ancestry"`
	Sections  []*TemplateSection `json:"sections"`
	Unmet     int                `json:"unmet"`     // How many choices are not made as they ask to be
	Undecided int                `json:"undecided"` // How many items need a modifier to be picked
}

// TemplateSection holds what a template puts in one of the character's lists.
type TemplateSection struct {
	List string         `json:"list"`
	Rows []*TemplateRow `json:"rows"`
}

// TemplateRow is an item of a template. Those inside a choice that has not been picked itself are left out.
type TemplateRow struct {
	Choice    *TemplateChoice `json:"choice,omitempty"`
	Part      *Part           `json:"part,omitempty"` // Set if there is something to decide about it
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Notes     string          `json:"notes"`
	Cost      string          `json:"cost"`
	Children  []*TemplateRow  `json:"children,omitempty"`
	Container bool            `json:"container"`
	Option    bool            `json:"option"` // Whether it can be picked, or not
	Picked    bool            `json:"picked"`
	Skipped   bool            `json:"skipped"`   // Whether it is left out, though the template would bring it
	Undecided bool            `json:"undecided"` // Whether one of its modifiers has to be picked
}

// TemplateChoice is what has to be picked from the options in a row.
type TemplateChoice struct {
	Kind    string `json:"kind"`    // What is counted: count, points, value or weight
	Compare string `json:"compare"` // How that has to compare to the target: is, is_not, at_least, at_most or any
	Target  string `json:"target"`
	Total   string `json:"total"`
	Met     bool   `json:"met"`
}

// templatePart is what a template holds for one list, still as it is in the template save for the answers.
type templatePart interface {
	view(t *Template) *TemplateSection
	settle()
	undecided() bool
	place(file string) error
}

type templateRows[T gurps.Node[T]] struct {
	list    *itemList[T]
	picked  map[string]bool
	skipped map[string]bool
	rows    []T
}

type loadedTemplate struct {
	template *gurps.Template
	traits   *templateRows[*gurps.Trait]
	parts    []templatePart
}

// loadTemplate reads the template the edit names and puts the answers into its items.
func (c *edit) loadTemplate(e *gurps.Entity) (*loadedTemplate, error) {
	if !validLibraryFile(c.File, templatesExt) {
		return nil, &EditError{Code: CodeNotInLibrary}
	}
	template, err := gurps.NewTemplateFromFile(os.DirFS(libraryDir), c.File)
	if err != nil {
		slog.Warn("unable to read a template of the library", "file", c.File, "error", err)
		return nil, &EditError{Code: CodeNotInLibrary}
	}
	result := &loadedTemplate{template: template}
	if result.traits, err = newTemplateRows(c, traitList(e), template.Traits); err != nil {
		return nil, err
	}
	skills, err := newTemplateRows(c, skillList(e), template.Skills)
	if err != nil {
		return nil, err
	}
	spells, err := newTemplateRows(c, spellList(e), template.Spells)
	if err != nil {
		return nil, err
	}
	equipment, err := newTemplateRows(c, equipmentList(e, true), template.Equipment)
	if err != nil {
		return nil, err
	}
	notes, err := newTemplateRows(c, noteList(e), template.Notes)
	if err != nil {
		return nil, err
	}
	result.parts = []templatePart{result.traits, skills, spells, equipment, notes}
	return result, nil
}

func newTemplateRows[T gurps.Node[T]](c *edit, list *itemList[T], rows []T) (*templateRows[T], error) {
	var none T
	result := &templateRows[T]{list: list, picked: setOf(c.Picks), skipped: setOf(c.Skips)}
	for _, row := range rows {
		item := row.Clone(gurps.LibraryFile{}, list.owner, none, gurps.Copy)
		if err := putAnswers(c, item, list); err != nil {
			return nil, err
		}
		result.rows = append(result.rows, item)
	}
	return result, nil
}

func setOf(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// viewTemplate returns what the template the edit names would do.
func (c *edit) viewTemplate(e *gurps.Entity) (*Template, error) {
	loaded, err := c.loadTemplate(e)
	if err != nil {
		return nil, err
	}
	base := path.Base(c.File)
	result := &Template{
		Name:     strings.TrimSuffix(base, path.Ext(base)),
		Notes:    loaded.template.LocalNotes,
		Sections: []*TemplateSection{},
	}
	if loaded.template.BodyType != nil {
		result.Body = loaded.template.BodyType.Name
	}
	total := gurps.NumericRangeOf(0)
	for _, part := range loaded.parts {
		section := part.view(result)
		if len(section.Rows) != 0 {
			result.Sections = append(result.Sections, section)
		}
		if one, ok := part.(interface{ points() gurps.NumericRange }); ok {
			total = total.Add(one.points())
		}
	}
	result.Points = total.Comma()
	loaded.traits.settle()
	if len(activeAncestries(loaded.traits.rows)) != 0 {
		var names []string
		for _, one := range activeAncestries(e.Traits) {
			names = append(names, one.String())
		}
		result.Ancestry = strings.Join(names, ", ")
	}
	return result, nil
}

// applyTemplate puts what was picked from the template on the sheet, the way the desktop application does.
func (c *edit) applyTemplate(e *gurps.Entity) error {
	loaded, err := c.loadTemplate(e)
	if err != nil {
		return err
	}
	if !c.Force {
		var state Template
		for _, part := range loaded.parts {
			part.view(&state)
		}
		if state.Unmet != 0 {
			return &EditError{Code: CodeUnmet}
		}
	}
	for _, part := range loaded.parts {
		part.settle()
		if part.undecided() {
			return &EditError{Code: CodeUndecided, Field: fieldModifiers}
		}
	}
	if loaded.template.BodyType != nil {
		e.SheetSettings.BodyType = loaded.template.BodyType.Clone(e, nil)
	}
	if c.ReplaceAncestry && len(activeAncestries(loaded.traits.rows)) != 0 {
		for _, one := range activeAncestries(e.Traits) {
			one.SetDisabled(true)
		}
	}
	for _, part := range loaded.parts {
		if err = part.place(c.File); err != nil {
			return err
		}
	}
	return nil
}

// activeAncestries is gurps.ActiveAncestryTraits, save that it does not look up the ancestries, which the worker has no
// access to.
func activeAncestries(list []*gurps.Trait) []*gurps.Trait {
	var result []*gurps.Trait
	gurps.Traverse(func(t *gurps.Trait) bool {
		if t.Container() && t.ContainerType == traitcontainer.Ancestry {
			result = append(result, t)
		}
		return false
	}, true, false, list...)
	return result
}

func (p *templateRows[T]) view(t *Template) *TemplateSection {
	return &TemplateSection{List: p.list.name, Rows: p.viewRows(t, p.rows, false)}
}

// viewRows describes the rows, which are the options of a choice if so said.
func (p *templateRows[T]) viewRows(t *Template, rows []T, options bool) []*TemplateRow {
	result := make([]*TemplateRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, p.viewRow(t, row, options))
	}
	return result
}

func (p *templateRows[T]) viewRow(t *Template, row T, option bool) *TemplateRow {
	id := string(row.ID())
	one := &TemplateRow{ID: id, Name: shorten(row.String(), maxLibraryNameLength), Container: row.Container()}
	if option && gurps.IsOrganizingGroup(row) {
		one.Children = p.viewRows(t, row.NodeChildren(), true)
		return one
	}
	one.Option = option
	one.Picked = p.picked[id]
	one.Cost = p.cost(row)
	if noted, ok := any(row).(interface{ Notes() string }); ok {
		one.Notes = shorten(noted.Notes(), maxLibraryNotesLength)
	}
	isChoice := gurps.IsTemplateChoiceContainer(row)
	if isChoice {
		one.Choice = p.choice(row)
	}
	one.Skipped = !option && p.skipped[id]
	if one.Skipped || (option && !one.Picked) {
		return one
	}
	if isChoice {
		if !one.Choice.Met {
			t.Unmet++
		}
		one.Children = p.viewRows(t, row.NodeChildren(), true)
		return one
	}
	if one.Undecided = undecided(row); one.Undecided {
		t.Undecided++
	}
	part := &Part{ID: id, Name: one.Name, Container: one.Container, Questions: questions(row), Fields: p.toDecide(row, option)}
	if len(part.Questions) != 0 || len(part.Fields) != 0 {
		one.Part = part
	}
	one.Children = p.viewRows(t, row.NodeChildren(), false)
	return one
}

// toDecide returns the fields of the row worth changing: its modifiers and, if it was picked, how much of it there is.
func (p *templateRows[T]) toDecide(row T, option bool) map[string]any {
	fields := fieldValues(p.list.fields(row))
	result := make(map[string]any)
	if options, ok := fields[fieldModifiers].([]*Option); ok && len(options) != 0 {
		result[fieldModifiers] = options
	}
	if option && !row.Container() {
		for _, name := range []string{fieldPoints, "levels", fieldQuantity} {
			if trait, ok := any(row).(*gurps.Trait); ok && !trait.IsLeveled() {
				break
			}
			if value, ok := fields[name]; ok {
				result[name] = value
			}
		}
	}
	return result
}

func (p *templateRows[T]) cost(row T) string {
	switch one := any(row).(type) {
	case *gurps.Equipment:
		return measureText(one, picker.Value, p.measure(row, picker.Value))
	case *gurps.Note:
		return ""
	default:
		return p.measure(row, picker.Points).Comma()
	}
}

// points returns what everything costs.
func (p *templateRows[T]) points() gurps.NumericRange {
	total := gurps.NumericRangeOf(0)
	var none T
	if _, isEquipment := any(none).(*gurps.Equipment); !isEquipment {
		for _, row := range p.kept(p.rows) {
			total = total.Add(p.measure(row, picker.Points))
		}
	}
	return total
}

func (p *templateRows[T]) choice(row T) *TemplateChoice {
	tp := choiceOf(row)
	total := p.total(row, tp.Type)
	return &TemplateChoice{
		Kind:    tp.Type.Key(),
		Compare: tp.Qualifier.Compare.EnsureValid().Key(),
		Target:  measureText(row, tp.Type, gurps.NumericRangeOf(tp.Qualifier.Qualifier)),
		Total:   measureText(row, tp.Type, total),
		Met:     total.CanSatisfy(tp.Qualifier),
	}
}

func choiceOf[T gurps.Node[T]](row T) gurps.TemplatePicker {
	if provider, ok := any(row).(gurps.TemplatePickerProvider); ok {
		_, tp := provider.TemplatePickerData()
		return *tp
	}
	return gurps.TemplatePicker{Qualifier: criteria.Number{}}
}

// total returns what was picked from the choice comes to.
func (p *templateRows[T]) total(choice T, kind picker.Type) gurps.NumericRange {
	total := gurps.NumericRangeOf(0)
	for _, one := range gurps.TemplateChoiceOptions(choice) {
		if p.picked[string(one.ID())] {
			total = total.Add(p.measure(one, kind))
		}
	}
	return total
}

// measure returns what the row counts toward a choice made by the kind, as the desktop application works it out: a
// choice counts by what was picked from it, or what it asks for as long as nothing was.
func (p *templateRows[T]) measure(row T, kind picker.Type) gurps.NumericRange {
	if kind == picker.Count {
		return gurps.NumericRangeOf(fxp.One)
	}
	if gurps.IsTemplateChoiceContainer(row) {
		if slices.ContainsFunc(gurps.TemplateChoiceOptions(row), func(one T) bool { return p.picked[string(one.ID())] }) {
			return p.total(row, kind)
		}
		return gurps.PickerMeasureRange(row, kind, true, modifiersPicked)
	}
	if (!gurps.HasTemplatePickerData(row) && !p.holdsSkipped(row)) || countsAsWhole(row) {
		return gurps.PickerMeasureRange(row, kind, true, modifiersPicked)
	}
	total := gurps.NumericRangeOf(0)
	for _, child := range p.kept(row.NodeChildren()) {
		total = total.Add(p.measure(child, kind))
	}
	if eqp, ok := any(row).(*gurps.Equipment); ok && eqp.IsPhysicalContainer() {
		return gurps.PickerMeasureRangeWithContents(row, kind, true, modifiersPicked, total)
	}
	return total
}

// kept returns the rows without those that are left out.
func (p *templateRows[T]) kept(rows []T) []T {
	return slices.DeleteFunc(slices.Clone(rows), func(row T) bool { return p.skipped[string(row.ID())] })
}

func (p *templateRows[T]) holdsSkipped(row T) bool {
	if len(p.skipped) == 0 {
		return false
	}
	found := false
	gurps.Traverse(func(one T) bool {
		found = p.skipped[string(one.ID())]
		return found
	}, false, false, row.NodeChildren()...)
	return found
}

func countsAsWhole(row any) bool {
	trait, ok := row.(*gurps.Trait)
	return ok && (trait.ContainerType == traitcontainer.AlternativeAbilities || undecided(trait))
}

// modifiersPicked returns whether the modifiers of the row count as they stand, rather than as what they could be.
func modifiersPicked[T gurps.Node[T]](row T, _ bool) bool {
	return !undecided(row)
}

func measureText(row any, kind picker.Type, amount gurps.NumericRange) string {
	switch kind {
	case picker.Value:
		return "$" + amount.Comma()
	case picker.Weight:
		units := gurps.SheetSettingsFor(nil).DefaultWeightUnits
		if eqp, ok := row.(*gurps.Equipment); ok {
			units = gurps.SheetSettingsFor(gurps.EntityFromNode(eqp)).DefaultWeightUnits
		}
		if value, settled := amount.Settled(); settled {
			return units.Format(fxp.Weight(value))
		}
		return amount.Comma()
	default:
		return amount.Comma()
	}
}

// settle replaces each choice with what was picked from it.
func (p *templateRows[T]) settle() {
	var none T
	p.rows = p.settled(p.rows, none)
}

func (p *templateRows[T]) settled(rows []T, parent T) []T {
	var result []T
	for _, row := range p.kept(rows) {
		if gurps.IsTemplateChoiceContainer(row) {
			result = append(result, p.pickedFrom(row, parent)...)
			continue
		}
		if row.Container() {
			row.SetChildren(p.settled(row.NodeChildren(), row))
		}
		row.SetParent(parent)
		result = append(result, row)
	}
	return result
}

// pickedFrom returns what was picked from the container, with the groups that only organize its options kept as long as
// something was picked from them.
func (p *templateRows[T]) pickedFrom(container, parent T) []T {
	var result []T
	for _, child := range slices.Clone(container.NodeChildren()) {
		switch {
		case gurps.IsOrganizingGroup(child):
			if picked := p.pickedFrom(child, child); len(picked) != 0 {
				child.SetChildren(picked)
				child.SetParent(parent)
				result = append(result, child)
			}
		case p.picked[string(child.ID())]:
			result = append(result, p.settled([]T{child}, parent)...)
		}
	}
	return result
}

func (p *templateRows[T]) undecided() bool {
	found := false
	gurps.Traverse(func(row T) bool {
		found = undecided(row)
		return found
	}, false, false, p.rows...)
	return found
}

// place puts the rows in the list. A skill or spell the character has already, or that is in the template twice, gets
// their points added instead.
func (p *templateRows[T]) place(file string) error {
	var none T
	var placed []T
	for _, row := range p.rows {
		item := libraryCopy(row, p.list, none, file)
		if p.list.merge != nil && p.mergeInto(item, &placed) {
			continue
		}
		p.list.set(append(slices.Clone(p.list.get()), item))
		if p.list.received != nil {
			p.list.received(item)
		}
	}
	return nil
}

// mergeInto merges what it can of the item, and returns true if nothing is left of it.
func (p *templateRows[T]) mergeInto(item T, placed *[]T) bool {
	if !item.Container() {
		if p.list.merge(p.list.get(), item) || p.list.merge(*placed, item) {
			return true
		}
		*placed = append(*placed, item)
		return false
	}
	if !item.HasChildren() {
		return false
	}
	item.SetChildren(slices.DeleteFunc(slices.Clone(item.NodeChildren()), func(child T) bool {
		return p.mergeInto(child, placed)
	}))
	return !item.HasChildren()
}
