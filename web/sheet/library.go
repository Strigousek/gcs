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
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/nameable"
	"github.com/richardwilkes/toolbox/v3/tid"
)

const (
	maxLibraryNameLength  = 120
	maxLibraryNotesLength = 300
)

// The library the worker takes items from, as set by useLibrary.
var (
	libraryDir string
	// libraryKey is what the desktop application knows the library by, for it to recognize where items came from.
	libraryKey string
	// openLibraryFile is the file last read, as several requests for the same one tend to follow each other.
	openLibraryFile struct {
		rows     any
		name     string
		modified time.Time
	}
)

// LibraryItem is an entry of the library. Values that don't apply to its list are empty.
type LibraryItem struct {
	ID             string   `json:"id"`
	File           string   `json:"file"` // Relative to the library, separated by slashes
	List           string   `json:"list"` // Equipment is always in the carried list
	Name           string   `json:"name"`
	Group          string   `json:"group"` // The containers it is in, outermost first
	Notes          string   `json:"notes"`
	PageRef        string   `json:"pageRef"`
	Points         string   `json:"points"`
	PointsPerLevel string   `json:"pointsPerLevel"`
	Difficulty     string   `json:"difficulty"`
	Colleges       string   `json:"colleges"`
	Value          string   `json:"value"`
	Weight         string   `json:"weight"`
	TechLevel      string   `json:"techLevel"`
	Tags           []string `json:"tags"`
	Container      bool     `json:"container"`
}

// Part is an item about to be taken from the library, or one inside it that something has to be decided about.
type Part struct {
	Fields    map[string]any `json:"fields"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Questions []*Question    `json:"questions"`
	Container bool           `json:"container"`
}

// Question asks for the text to put in place of a placeholder in an item.
type Question struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Tip      string   `json:"tip"`
	Value    string   `json:"value"`
	Options  []string `json:"options"`
	FreeForm bool     `json:"freeForm"` // Whether anything other than the options can be entered
	Required bool     `json:"required"`
}

// answer holds what was decided about a Part.
type answer struct {
	Fields map[string]json.RawMessage `json:"fields"`
	Names  map[string]string          `json:"names"` // By the question's key; those left out stay open
}

// useLibrary makes dir the library, and no other. The model must not know of any, since it would then read all files
// the items on a sheet are from each time the sheet is recalculated, only to tell whether they have changed since.
func useLibrary(dir string) {
	libraryDir = dir
	libraries := gurps.GlobalSettings().Libraries
	libraryKey = libraries.Master().Key()
	for _, one := range libraries.List() {
		libraries.Remove(one.Key())
	}
}

// readLibrary lists what is in the library, in the order of its files. A file that can't be read is left out.
func readLibrary() ([]*LibraryItem, error) {
	items := []*LibraryItem{}
	fsys := os.DirFS(libraryDir)
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		var found []*LibraryItem
		switch strings.ToLower(path.Ext(name)) {
		case gurps.TraitsExt:
			found, err = readLibraryFile(name, traitList(nil), func(t *gurps.Trait, item *LibraryItem) {
				item.Notes = t.Notes()
				item.PageRef = t.PageRef
				item.Tags = t.Tags
				item.Points = t.AdjustedPoints(nil).Comma()
				if t.IsLeveled() {
					item.PointsPerLevel = t.PointsPerLevel.Comma()
				}
			})
		case gurps.SkillsExt:
			found, err = readLibraryFile(name, skillList(nil), func(s *gurps.Skill, item *LibraryItem) {
				item.Notes = s.Notes()
				item.PageRef = s.PageRef
				item.Tags = s.Tags
				if !s.Container() {
					item.Difficulty = s.Difficulty.Description(nil)
				}
			})
		case gurps.SpellsExt:
			found, err = readLibraryFile(name, spellList(nil), func(s *gurps.Spell, item *LibraryItem) {
				item.Notes = s.Notes()
				item.PageRef = s.PageRef
				item.Tags = s.Tags
				if !s.Container() {
					item.Difficulty = s.Difficulty.Description(nil)
					item.Colleges = strings.Join(s.CollegeWithReplacements(), ", ")
				}
			})
		case gurps.EquipmentExt:
			settings := gurps.SheetSettingsFor(nil)
			found, err = readLibraryFile(name, equipmentList(nil, true), func(e *gurps.Equipment, item *LibraryItem) {
				item.Notes = e.Notes()
				item.PageRef = e.PageRef
				item.Tags = e.Tags
				if !e.IsGroup() {
					// Those worked out from a placeholder are not known yet.
					if !strings.Contains(e.BaseValue, "@") {
						item.Value = settings.FormatEquipmentValue(e.AdjustedValue())
					}
					if !strings.Contains(e.BaseWeight, "@") {
						item.Weight = settings.FormatEquipmentWeight(e.AdjustedWeight(false, settings.DefaultWeightUnits))
					}
					item.TechLevel = e.TechLevel
				}
			})
		case gurps.TraitModifiersExt:
			found, err = readLibraryFile(name, traitModifierList(nil), func(m *gurps.TraitModifier, item *LibraryItem) {
				item.Notes = m.LocalNotes
				item.PageRef = m.PageRef
				item.Tags = m.Tags
				if !m.Container() {
					item.Value = m.CostDescription()
				}
			})
		case gurps.EquipmentModifiersExt:
			found, err = readLibraryFile(name, equipmentModifierList(nil), func(m *gurps.EquipmentModifier, item *LibraryItem) {
				item.Notes = m.LocalNotes
				item.PageRef = m.PageRef
				item.Tags = m.Tags
				if !m.Container() {
					item.Value = m.CostDescription()
					item.Weight = m.WeightDescription()
				}
			})
		case gurps.NotesExt:
			found, err = readLibraryFile(name, noteList(nil), func(n *gurps.Note, item *LibraryItem) {
				item.Name, item.Notes, _ = strings.Cut(strings.TrimSpace(item.Name), "\n")
				item.Name = strings.TrimLeft(item.Name, "# ")
				item.PageRef = n.PageRef
				item.Tags = n.Tags
			})
		case templatesExt:
			// Not read until used, as there are many of them and all that would be shown is in the name.
			base := path.Base(name)
			found = []*LibraryItem{{
				ID:   name,
				File: name,
				List: listTemplates,
				Name: strings.TrimSuffix(base, path.Ext(base)),
				Tags: []string{},
			}}
		}
		if err != nil {
			reason, _, _ := strings.Cut(err.Error(), "\n") // The rest is a stack trace
			slog.Warn("unable to read a file of the library", "file", name, "error", reason)
			return nil
		}
		items = append(items, found...)
		return nil
	})
	return items, err
}

func readLibraryFile[T gurps.Node[T]](name string, list *itemList[T], describe func(row T, item *LibraryItem)) ([]*LibraryItem, error) {
	rows, err := list.load(os.DirFS(libraryDir), name)
	if err != nil {
		return nil, err
	}
	var items []*LibraryItem
	gurps.Traverse(func(row T) bool {
		var groups []string
		var none T
		for parent := row.Parent(); parent != none; parent = parent.Parent() {
			groups = append(groups, parent.String())
		}
		slices.Reverse(groups)
		item := &LibraryItem{
			ID:        string(row.ID()),
			File:      name,
			List:      list.name,
			Name:      row.String(),
			Group:     strings.Join(groups, " / "),
			Container: row.Container(),
		}
		describe(row, item)
		item.Name = shorten(item.Name, maxLibraryNameLength)
		item.Notes = shorten(item.Notes, maxLibraryNotesLength)
		item.Tags = copyTags(item.Tags)
		items = append(items, item)
		return false
	}, false, false, rows...)
	return items, nil
}

func shorten(text string, length int) string {
	if runes := []rune(strings.TrimSpace(text)); len(runes) > length {
		return strings.TrimSpace(string(runes[:length-1])) + "…"
	}
	return strings.TrimSpace(text)
}

// taken returns a copy of the library item the edit names, with the answers put into it.
func taken[T gurps.Node[T]](c *edit, list *itemList[T]) (T, error) {
	var none T
	rows, err := libraryRows(c.File, list)
	if err != nil {
		return none, err
	}
	original := find(rows, c.ID)
	if original == none {
		return none, &EditError{Code: CodeNotInLibrary}
	}
	item := original.Clone(gurps.LibraryFile{}, list.owner, none, gurps.Copy)
	return item, putAnswers(c, item, list)
}

// putAnswers puts the answers into the item and those inside it.
func putAnswers[T gurps.Node[T]](c *edit, item T, list *itemList[T]) (err error) {
	gurps.Traverse(func(row T) bool {
		given := c.Answers[string(row.ID())]
		if given == nil {
			return false
		}
		if err = list.edit(row, given.Fields); err != nil {
			return true
		}
		values := make(map[string]string)
		row.FillWithNameableKeys(values, nil)
		for key := range values {
			if value, ok := given.Names[key]; ok {
				values[key] = value
			}
		}
		row.ApplyNameableKeys(values)
		return false
	}, false, false, item)
	return err
}

// validLibraryFile returns whether the name is that of a file in the library with the extension.
func validLibraryFile(name, ext string) bool {
	return fs.ValidPath(name) && strings.EqualFold(path.Ext(name), ext)
}

func libraryRows[T gurps.Node[T]](name string, list *itemList[T]) ([]T, error) {
	if !validLibraryFile(name, list.ext) {
		return nil, &EditError{Code: CodeNotInLibrary}
	}
	info, err := os.Stat(filepath.Join(libraryDir, filepath.FromSlash(name)))
	if err != nil {
		return nil, &EditError{Code: CodeNotInLibrary}
	}
	if openLibraryFile.name == name && openLibraryFile.modified.Equal(info.ModTime()) {
		if rows, ok := openLibraryFile.rows.([]T); ok {
			return rows, nil
		}
	}
	rows, err := list.load(os.DirFS(libraryDir), name)
	if err != nil {
		slog.Warn("unable to read a file of the library", "file", name, "error", err)
		return nil, &EditError{Code: CodeNotInLibrary}
	}
	openLibraryFile.name = name
	openLibraryFile.modified = info.ModTime()
	openLibraryFile.rows = rows
	return rows, nil
}

// partsOf returns the library item, with the answers so far put into it, and those inside it that have something to
// decide. The answers matter as the modifiers that are enabled bring questions of their own.
func partsOf[T gurps.Node[T]](c *edit, list *itemList[T]) ([]*Part, error) {
	item, err := taken(c, list)
	if err != nil {
		return nil, err
	}
	result := []*Part{}
	gurps.Traverse(func(row T) bool {
		part := &Part{
			ID:        string(row.ID()),
			Name:      row.String(),
			Container: row.Container(),
			Questions: questions(row),
			Fields:    fieldValues(list.fields(row)),
		}
		options, ok := part.Fields[fieldModifiers].([]*Option)
		if row == item || len(part.Questions) != 0 || (ok && len(options) != 0) {
			result = append(result, part)
		}
		return false
	}, false, false, item)
	return result, nil
}

func questions[T gurps.Node[T]](row T) []*Question {
	values := make(map[string]string)
	row.FillWithNameableKeys(values, nil)
	definitions := nameableDefinitions(row)
	result := make([]*Question, 0, len(values))
	for _, key := range slices.Sorted(maps.Keys(values)) {
		question := &Question{Key: key, Label: key, FreeForm: true}
		if definition, ok := definitions[key]; ok {
			if definition.Label != "" {
				question.Label = definition.Label
			}
			question.Tip = definition.Tooltip
			question.Options = definition.Options
			question.FreeForm = definition.FreeForm || len(definition.Options) == 0
			question.Required = definition.NotBlank
		} else if marker, valid := nameable.NewMarker(key); valid {
			question.Label = marker.Label
			question.Tip = marker.Tooltip
			question.Options = marker.Options
			question.FreeForm = marker.FreeForm
			question.Required = !marker.AllowEmpty
		}
		question.Options = copyTags(question.Options)
		if values[key] != nameable.Unset {
			question.Value = values[key]
		}
		result = append(result, question)
	}
	return result
}

// nameableDefinitions returns what describes the placeholders of the row, which include those of its enabled
// modifiers. Its own descriptions take precedence. The desktop application's function of the same name also describes
// those of granted items, which here go by their bare names.
func nameableDefinitions(row any) map[string]nameable.Detail {
	definitions := make(map[string]nameable.Detail)
	add := func(item nameable.Definer, links map[string]string) {
		defined := item.NameableDefinitions()
		for _, code := range slices.Sorted(maps.Keys(defined)) {
			key := code
			if linked, ok := links[code]; ok {
				key = linked
			}
			if _, exists := definitions[key]; !exists {
				definitions[key] = defined[code]
			}
		}
	}
	if definer, ok := row.(nameable.Definer); ok {
		add(definer, nil)
	}
	switch one := row.(type) {
	case *gurps.Trait:
		addModifierDefinitions(one.Modifiers, one.NameableLinks, add)
	case *gurps.Equipment:
		addModifierDefinitions(one.Modifiers, one.NameableLinks, add)
	}
	return definitions
}

func addModifierDefinitions[T gurps.Node[T]](modifiers []T, links map[tid.TID]map[string]string,
	add func(item nameable.Definer, links map[string]string),
) {
	gurps.Traverse(func(one T) bool {
		if definer, ok := any(one).(nameable.Definer); ok {
			add(definer, links[one.ID()])
		}
		return false
	}, true, false, modifiers...)
}

// take puts a library item on the sheet, the way the desktop application does.
func take[T gurps.Node[T]](c *edit, list *itemList[T]) error {
	parent, err := findContainer(list.get(), c.Parent)
	if err != nil {
		return err
	}
	item, err := taken(c, list)
	if err != nil {
		return err
	}
	open := false
	gurps.Traverse(func(row T) bool {
		open = undecided(row)
		return open
	}, false, false, item)
	if open {
		return &EditError{Code: CodeUndecided, Field: fieldModifiers}
	}
	item = libraryCopy(item, list, parent, c.File)
	if list.merge != nil && !item.Container() && list.merge(list.get(), item) {
		return nil
	}
	list.setSiblings(parent, append(list.siblings(parent), item))
	if list.received != nil {
		list.received(item)
	}
	return nil
}

// undecided returns whether the item has a modifier choice that must be, but was not, made.
func undecided(item any) bool {
	switch one := item.(type) {
	case *gurps.Trait:
		return len(gurps.UnresolvedModifierChoices(one.Modifiers...)) != 0
	case *gurps.Equipment:
		return len(gurps.UnresolvedModifierChoices(one.Modifiers...)) != 0
	default:
		return false
	}
}

// libraryCopy returns a copy of the item, which is from the file of the library, that is ready to be put in the list.
func libraryCopy[T gurps.Node[T]](item T, list *itemList[T], parent T, file string) T {
	item = item.Clone(gurps.LibraryFile{Library: libraryKey, Path: file}, list.owner, parent, gurps.Reference)
	gurps.ClearTemplatePickerData(item)
	gurps.ClearPreconfigured(item)
	if list.arriving != nil {
		list.arriving(item)
	}
	return item
}

// learnable is a skill or a spell.
type learnable[T gurps.Node[T]] interface {
	gurps.Node[T]
	gurps.RawPointsAdjuster
	gurps.TechLevelProvider
	NameableReplacements() map[string]string
}

// mergePoints adds the points of the item to one just like it in the list, if there is one.
func mergePoints[T learnable[T]](list []T, item T) bool {
	hash := gurps.Hash64(item)
	merged := false
	gurps.Traverse(func(one T) bool {
		if !gurps.IsGranted(one) && gurps.Hash64(one) == hash && gurps.SameItem(one, item) {
			one.SetRawPoints(one.RawPoints() + item.RawPoints())
			merged = true
		}
		return merged
	}, true, true, list...)
	return merged
}

func resolveTechLevels[T learnable[T]](item T, techLevel string) {
	gurps.Traverse(func(one T) bool {
		gurps.ResolveEmptyTechLevel(one, techLevel)
		return false
	}, false, true, item)
}
