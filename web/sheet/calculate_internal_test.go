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
	"testing"

	"github.com/richardwilkes/gcs/v5/model/gurps/calculator"
	"github.com/richardwilkes/toolbox/v3/check"
)

// The options are matched to the choices by their position alone.
func TestCalculatorOptions(t *testing.T) {
	c := check.New(t)
	c.Equal(len(calculator.ThrowingTiers()), len(throwingOptions))
	c.Equal(len(calculator.ThrowingArtTiers()), len(throwingArtOptions))
	c.Equal(len(calculator.TerrainChoices()), len(terrainOptions))
	c.Equal(len(calculator.WeatherChoices()), len(weatherOptions))
	c.Equal(len(calculator.HikingHeatChoices()), len(heatOptions))
	c.Equal(len(calculator.HikingFitnessChoices()), len(fitnessOptions))
	c.Equal(len(calculator.HikingRecoverEnergyChoices()), len(recoverEnergyOptions))
	c.Equal(len(calculator.CollisionShapes()), len(shapeOptions))
	c.Equal(len(calculator.CollisionSurfaces()), len(surfaceOptions))
	c.Equal(len(calculator.TerminalVelocityChoices()), len(terminalOptions)+1) // There is no custom one here
	c.Equal(len(calculator.CollisionAngleChoices()), len(angleOptions))
	c.Equal(len(calculator.BlastSituationChoices()), len(situationOptions))
	c.Equal(len(calculator.ExplosionEnvironmentChoices()), len(environmentOptions))
	c.Equal(len(calculator.TargetPostureChoices()), len(postureOptions))
	for i, one := range terrainOptions {
		c.Equal(one == "dirtRoad", calculator.TerrainChoices()[i].Default)
	}
}
