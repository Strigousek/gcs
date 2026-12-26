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
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/gurpstest"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/toolbox/v3/check"
)

func TestMain(m *testing.M) {
	gurpstest.RaiseScriptExecTimeLimit()
	dir, err := os.MkdirTemp("", "gcsweb")
	if err != nil {
		panic(err)
	}
	sheet.Init(dir)
	code := m.Run()
	if err = os.RemoveAll(dir); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func readTestFile(c check.Checker, name string) []byte {
	data, err := os.ReadFile("../../model/gurps/testdata/" + name)
	c.NoError(err)
	return data
}

func TestLoadMatchesModel(t *testing.T) {
	c := check.New(t)
	s, err := sheet.Load(readTestFile(c, "issue767.gcs"))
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
	s, err := sheet.Load([]byte(`{"file_type":"character","version":5,"total_points":0}`))
	c.NoError(err)
	data, err := json.Marshal(s)
	c.NoError(err)
	c.False(strings.Contains(string(data), "null"), string(data))
}

func TestLoadRejectsOtherData(t *testing.T) {
	c := check.New(t)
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
		_, err := sheet.Load([]byte(data))
		c.HasError(err, name)
		c.True(strings.HasPrefix(err.Error(), sheet.ErrInvalid.Error()), name)
	}
}

func TestLoadAcceptsByteOrderMark(t *testing.T) {
	c := check.New(t)
	_, err := sheet.Load(append([]byte("\xef\xbb\xbf"), readTestFile(c, "issue767.gcs")...))
	c.NoError(err)
}

func TestLoadIsConcurrencySafe(t *testing.T) {
	c := check.New(t)
	data := readTestFile(c, "issue767.gcs")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := sheet.Load(data)
			c.NoError(err)
			c.Equal("Issue 767", s.Profile.Name)
		})
	}
	wg.Wait()
}
