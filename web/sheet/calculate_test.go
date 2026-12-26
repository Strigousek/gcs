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
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/richardwilkes/gcs/v5/web/sheet"
)

func (g *game) calculate(calculator string, inputs map[string]string) *sheet.Calculation {
	request, err := json.Marshal(map[string]any{"calculator": calculator, "inputs": inputs})
	g.c.NoError(err)
	result, err := g.engine.Calculate(g.t.Context(), g.data, request)
	g.c.NoError(err, calculator)
	return result
}

func results(calculation *sheet.Calculation) map[string]string {
	found := make(map[string]string)
	for _, one := range calculation.Results {
		found[one.Key] = one.Value
	}
	return found
}

func TestCalculators(t *testing.T) {
	g := newGame(t)
	for _, one := range []string{
		"jump", "throw", "hike", "fall", "collision", "explosion", "area", "demolition", "scatter",
	} {
		g.c.NotEqual(0, len(g.calculate(one, nil).Results), one)
	}
	// Move 5: 5 x 2 - 3 yards, in feet
	g.c.Equal("7'", results(g.calculate("jump", nil))["broadJump"])
	g.c.Equal("10", results(g.calculate("fall", map[string]string{"distance": "4,5"}))["velocity"])
	g.c.Equal("2d cr", results(g.calculate("fall", nil))["damage"])
	g.c.Equal("6d×2 cr ex", results(g.calculate("demolition", nil))["damage"])
	g.c.Equal("5", results(g.calculate("scatter", map[string]string{"margin": "3", "squared": "yes"}))["scatter"])
	hike := g.calculate("hike", map[string]string{"restMinutes": "60"})
	g.c.Equal("25 mi", results(hike)["perDay"])
	g.c.Equal(9, len(hike.Hours))
	self := results(g.calculate("explosion", map[string]string{"blast": "2d", "situation": "threwSelf"}))
	g.c.Equal("12", self["penetrating"])
	g.c.Equal("10", self["coverDR"])
}

func TestCalculatorRejects(t *testing.T) {
	g := newGame(t)
	for request, want := range map[string]*sheet.EditError{
		`{"calculator":"jump","inputs":{"runningStart":"x"}}`:  {Code: sheet.CodeBadNumber, Field: "runningStart"},
		`{"calculator":"throw","inputs":{"weight":"-1 lb"}}`:   {Code: sheet.CodeBadWeight, Field: "weight"},
		`{"calculator":"hike","inputs":{"terrain":"x"}}`:       {Code: sheet.CodeBadValue, Field: "terrain"},
		`{"calculator":"explosion","inputs":{"blast":"boom"}}`: {Code: sheet.CodeBadDice, Field: "blast"},
		`{"calculator":"x"}`: {Code: sheet.CodeBadEdit},
		`[]`:                 {Code: sheet.CodeBadEdit},
	} {
		_, err := g.engine.Calculate(t.Context(), g.data, []byte(request))
		rejected, ok := errors.AsType[*sheet.EditError](err)
		g.c.True(ok, request)
		g.c.Equal(want, rejected, request)
	}
}

func TestExport(t *testing.T) {
	g := newGame(t)
	names, err := g.engine.ExportTemplates()
	g.c.NoError(err)
	g.c.Equal([]string{}, names)
	g.withLibrary()
	dir := filepath.Join(g.library, "Output Templates")
	g.c.NoError(os.Mkdir(dir, 0o700))
	for name, content := range map[string]string{
		"Page.html":  "GCS HTML Template v1\n{{range .Traits}}<p>{{.Description}}</p>{{end}}",
		"Notes.txt":  "GCS Text Template v1\n{{range .Notes}}{{.Description}}{{end}}",
		"Broken.txt": "GCS Text Template v1\n{{",
		"Old.md":     "@PORTRAIT",
	} {
		g.c.NoError(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	names, err = g.engine.ExportTemplates()
	g.c.NoError(err)
	g.c.Equal([]string{"Broken.txt", "Notes.txt", "Old.md", "Page.html"}, names)
	data, name, err := g.engine.Export(t.Context(), g.data, "Page.html", "Hero")
	g.c.NoError(err)
	g.c.Equal("Hero.html", name)
	g.c.True(strings.Contains(string(data), "<p>Luck</p>"))
	_, _, err = g.engine.Export(t.Context(), g.data, "Broken.txt", "Hero")
	g.c.HasError(err)
	_, _, err = g.engine.Export(t.Context(), g.data, "../Book.adq", "Hero")
	g.c.HasError(err)

	var character map[string]any
	g.c.NoError(json.Unmarshal(g.data, &character))
	profile, ok := character["profile"].(map[string]any)
	g.c.True(ok)
	profile["portrait"] = "iVBORw0KGgo="
	withPortrait, err := json.Marshal(character)
	g.c.NoError(err)
	data, name, err = g.engine.Export(t.Context(), withPortrait, "Old.md", "Hero")
	g.c.NoError(err)
	g.c.Equal("Hero.zip", name)
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	g.c.NoError(err)
	g.c.Equal(2, len(archive.File))
}
