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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/gurpstest"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/toolbox/v3/check"
)

func TestMain(m *testing.M) {
	gurpstest.RaiseScriptExecTimeLimit()
	sheet.RunWorkerIfRequested()
	dir, err := os.MkdirTemp("", "gcsweb")
	if err != nil {
		panic(err)
	}
	gurps.SettingsPath = filepath.Join(dir, "prefs.json")
	code := m.Run()
	if err = os.RemoveAll(dir); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func newEngine(t *testing.T, timeout time.Duration, memoryLimit uint64) *sheet.Engine {
	t.Helper()
	engine := sheet.NewEngine(t.TempDir(), t.TempDir(), timeout, memoryLimit)
	t.Cleanup(engine.Close)
	return engine
}

func characterWithNotes(c check.Checker, texts ...string) []byte {
	notes := make([]map[string]string, len(texts))
	for i, text := range texts {
		notes[i] = map[string]string{"markdown": text}
	}
	data, err := json.Marshal(map[string]any{"file_type": "character", "version": 5, "notes": notes})
	c.NoError(err)
	return data
}

func readTestFile(c check.Checker, name string) []byte {
	data, err := os.ReadFile("../../model/gurps/testdata/" + name)
	c.NoError(err)
	return data
}

func TestLoadMatchesModel(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	s, err := engine.Load(t.Context(), readTestFile(c, "issue767.gcs"))
	c.NoError(err)
	c.Equal("Issue 767", s.Profile.Name)
	c.Equal("ST", s.Primary[0].Name)
	c.Equal("10", s.Primary[0].Current)
	c.Equal(5, len(s.Encumbrance))
	e, err := gurps.NewEntityFromFile(os.DirFS("../../model/gurps/testdata"), "issue767.gcs")
	c.NoError(err)
	c.Equal(e.UnspentPoints().Comma(), s.Points.Unspent)
	c.Equal(gurps.Roller.Format(e.Swing()), s.Swing)
	c.Equal(len(e.Skills), len(s.Skills))
	for i, skill := range e.Skills {
		c.Equal(skill.String(), s.Skills[i].Name)
		c.Equal(skill.CalculateLevel(nil).LevelAsString(false), s.Skills[i].Level)
	}
}

// TestLoadHasNoNullLists guards what the client relies on to iterate every list without checking it first.
func TestLoadHasNoNullLists(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	s, err := engine.Load(t.Context(), []byte(`{"file_type":"character","version":5,"total_points":0}`))
	c.NoError(err)
	data, err := json.Marshal(s)
	c.NoError(err)
	c.False(strings.Contains(string(data), "null"), string(data))
}

func TestLoadRejectsOtherData(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	valid := string(readTestFile(c, "issue767.gcs"))
	for name, data := range map[string]string{
		"empty":        "",
		"not json":     "hello",
		"array":        "[]",
		"truncated":    valid[:len(valid)/2],
		"another kind": `{"file_type":"template","version":5}`,
		"no header":    `{"name":"x"}`,
		"too new":      `{"file_type":"character","version":9999}`,
	} {
		_, err := engine.Load(t.Context(), []byte(data))
		c.HasError(err, name)
		c.True(errors.Is(err, sheet.ErrInvalid), name)
	}
}

func TestLoadAcceptsByteOrderMark(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	_, err := engine.Load(t.Context(), append([]byte("\xef\xbb\xbf"), readTestFile(c, "issue767.gcs")...))
	c.NoError(err)
}

func TestLoadIsConcurrencySafe(t *testing.T) {
	c := check.New(t)
	engine := newEngine(t, time.Minute, 0)
	data := readTestFile(c, "issue767.gcs")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := engine.Load(t.Context(), data)
			c.NoError(err)
			c.Equal("Issue 767", s.Profile.Name)
		})
	}
	wg.Wait()
}

func TestLoadStopsHostileScripts(t *testing.T) {
	c := check.New(t)
	valid := readTestFile(c, "issue767.gcs")
	endless := make([]string, 200)
	for i := range endless {
		endless[i] = fmt.Sprintf("<script>for(;;);%d</script>", i)
	}
	for name, notes := range map[string][]string{
		"regular expression": {"<script>/^(?=a)(a+)+$/.test('" + strings.Repeat("a", 40) + "!')</script>"},
		"many scripts":       endless,
	} {
		engine := newEngine(t, 2*time.Second, 0)
		_, err := engine.Load(t.Context(), characterWithNotes(c, notes...))
		c.True(errors.Is(err, sheet.ErrTooCostly), name, err)
		_, err = engine.Load(t.Context(), valid)
		c.NoError(err, name)
	}
}

func TestMemoryLimit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("memory is only limited on Linux")
	}
	c := check.New(t)
	engine := newEngine(t, time.Minute, 1<<30)
	for _, script := range []string{"'a'.repeat(3e9).length", "new ArrayBuffer(3e9).byteLength"} {
		_, err := engine.Load(t.Context(), characterWithNotes(c, "<script>"+script+"</script>"))
		c.True(errors.Is(err, sheet.ErrTooCostly), script, err)
		_, err = engine.Load(t.Context(), readTestFile(c, "issue767.gcs"))
		c.NoError(err, script)
	}
}

// TestShownAsOnTheDesktop covers values the exporter, which the rest of the sheet resembles, gets differently.
func TestShownAsOnTheDesktop(t *testing.T) {
	c := check.New(t)
	e := gurps.NewEntity()
	skill := gurps.NewSkill(e, nil, false)
	skill.Name = "Physics"
	skill.OptionalSpecialization = "Optics"
	e.Skills = append(e.Skills, skill)
	for _, def := range e.SheetSettings.Attributes.List(true) {
		for _, threshold := range def.Thresholds {
			threshold.Explanation = "is <script>1+1</script>"
		}
	}
	path := filepath.Join(t.TempDir(), "x.gcs")
	c.NoError(e.Save(path))
	data, err := os.ReadFile(path)
	c.NoError(err)
	s, err := newEngine(t, time.Minute, 0).Load(t.Context(), data)
	c.NoError(err)
	difficulty := skill.AdjustedDifficulty()
	c.NotEqual(skill.Difficulty.Description(e), difficulty.Description(e))
	c.Equal(difficulty.Description(e), s.Skills[0].Difficulty)
	c.Equal("is 2", s.Pools[0].StateTip)
}
