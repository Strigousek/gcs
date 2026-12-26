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
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/richardwilkes/gcs/v5/model/fxp"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/calculator"
	"github.com/richardwilkes/rpgtools/dice"
)

// Calculation is what a calculator needs to know, with the values it used, and what it came to. The client knows the
// calculators, inputs, options, results and notes by their keys, and has the texts for them.
type Calculation struct {
	Inputs  []*CalculatorInput  `json:"inputs"`
	Results []*CalculatorResult `json:"results"`
	Notes   []string            `json:"notes"`
	Hours   []*HikingHour       `json:"hours,omitempty"`
}

// CalculatorInput is a value a calculator needs. Its Kind is number, weight, dice, check or choice.
type CalculatorInput struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Value   string   `json:"value"` // Of a check, empty unless it is set
	Options []string `json:"options,omitempty"`
}

// CalculatorResult is something a calculator came to.
type CalculatorResult struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// HikingHour is a part of a day of hiking.
type HikingHour struct {
	Kind      string `json:"kind"` // march, rest or stop
	Condition string `json:"condition"`
	Elapsed   string `json:"elapsed"`
	Total     string `json:"total"`
	FPChange  string `json:"fpChange"`
	FPLeft    string `json:"fpLeft"`
}

// Keys that more than one calculator uses.
const (
	keyDistance    = "distance"
	keyExtraEffort = "extraEffort"
	keyVelocity    = "velocity"
	keyDamage      = "damage"
	keyMargin      = "margin"
	keyHP          = "hp"
	keyDR          = "dr"
	keyShape       = "shape"
	keyNone        = "none"
)

var maxInput = fxp.FromInteger(1_000_000)

// The keys of the options, in the order the calculator package has them.
var (
	throwingOptions    = []string{keyNone, "one", "two"}
	throwingArtOptions = []string{keyNone, "zero", "one"}
	terrainOptions     = []string{
		"brokenGround", "deepSnow", "desert", "hardDesert", "forest", "denseForest", "lightForest", "frozenLake",
		"frozenRiver", "rollingHills", "steepHills", "jungle", "mountains", "mud", "plains", "cobblestone", "dirtRoad",
		"gravelRoad", "pavedRoad", "sand", "hardSand", "swamp",
	}
	weatherOptions       = []string{"normal", "rain", "sleet", "snow", "heavySnow"}
	heatOptions          = []string{"temperate", "hot", "hotArmored"}
	fitnessOptions       = []string{"average", "fit", "veryFit"}
	recoverEnergyOptions = []string{keyNone, "skill15", "skill20"}
	shapeOptions         = []string{"blunt", "bullet", "sharp", "spiked"}
	surfaceOptions       = []string{"hard", "soft", "elastic", "water"}
	terminalOptions      = []string{"spreadEagled", "swanDive", "streamlined", keyNone}
	angleOptions         = []string{"headOn", "rearEnd", "sideOn"}
	situationOptions     = []string{"caught", "struck", "threwSelf", "inside"}
	environmentOptions   = []string{"air", "underwater", "vacuum"}
	postureOptions       = []string{"standing", "crouching", "prone"}
	conditionKeys        = []string{"", "veryTired", "exhausted", "unconscious"}
	hourKeys             = []string{"march", "rest", "stop"}
)

type calculateRequest struct {
	Inputs     map[string]string `json:"inputs"`
	Calculator string            `json:"calculator"`
}

// calculation gathers the inputs and results of a calculator. The first input that can't be used is kept in err.
type calculation struct {
	*Calculation
	entity *gurps.Entity
	given  map[string]string
	err    error
}

var calculators = map[string]func(*calculation){
	"jump":       (*calculation).jump,
	"throw":      (*calculation).throw,
	"hike":       (*calculation).hike,
	"fall":       (*calculation).fall,
	"collision":  (*calculation).collision,
	"explosion":  (*calculation).explosion,
	"area":       (*calculation).area,
	"demolition": (*calculation).demolition,
	"scatter":    (*calculation).scatter,
}

// Calculate returns what a calculator comes to for the character in data. The request names the calculator and has the
// inputs, by their keys; those left out are taken from the character. It fails as Edit does.
func (e *Engine) Calculate(ctx context.Context, data, request []byte) (*Calculation, error) {
	reply, err := e.request(ctx, &message{kind: requestCalculate, head: request, body: data})
	if err != nil {
		return nil, err
	}
	var result Calculation
	err = json.Unmarshal(reply.head, &result)
	return &result, err
}

func (r *calculateRequest) calculate(e *gurps.Entity) (*Calculation, error) {
	calculate, ok := calculators[r.Calculator]
	if !ok {
		return nil, &EditError{Code: CodeBadEdit}
	}
	e.Recalculate()
	c := &calculation{
		Calculation: &Calculation{Results: []*CalculatorResult{}, Notes: []string{}},
		entity:      e,
		given:       r.Inputs,
	}
	calculate(c)
	return c.Calculation, c.err
}

func (c *calculation) input(key, kind, standard string, options ...string) string {
	value, ok := c.given[key]
	if !ok {
		value = standard
	}
	c.Inputs = append(c.Inputs, &CalculatorInput{Key: key, Kind: kind, Value: value, Options: options})
	return value
}

func (c *calculation) reject(code, key string) {
	if c.err == nil {
		c.err = &EditError{Code: code, Field: key}
	}
}

func (c *calculation) number(key string, standard, minimum, maximum fxp.Int) fxp.Int {
	value, code := parseNumber(c.input(key, "number", standard.String()), minimum, maximum)
	if code != "" {
		c.reject(code, key)
	}
	return value
}

func (c *calculation) amount(key string, standard fxp.Int) fxp.Int {
	return c.number(key, standard, 0, maxInput)
}

func (c *calculation) whole(key string, standard, minimum, maximum int) int {
	return c.number(key, fxp.FromInteger(standard), fxp.FromInteger(minimum), fxp.FromInteger(maximum)).AsInteger[int]()
}

func (c *calculation) extraEffort() int {
	return -c.whole(keyExtraEffort, 0, 0, 100)
}

func (c *calculation) weight(key string, standard fxp.Weight) fxp.Weight {
	units := c.entity.SheetSettings.DefaultWeightUnits
	value, ok := normalizeCommas(c.input(key, "weight", units.Format(standard)))
	weight, err := fxp.WeightFromString(value, units)
	if !ok || err != nil || weight < 0 || fxp.Int(weight) > maxInput {
		c.reject(CodeBadWeight, key)
	}
	return weight
}

func (c *calculation) dice(key, standard string) dice.Dice {
	value := c.input(key, "dice", standard)
	result := gurps.Roller.Parse(value)
	if value != "" && calculator.DiceOfDamage(result) == 0 {
		c.reject(CodeBadDice, key)
	}
	return result
}

func (c *calculation) check(key string) bool {
	return c.input(key, "check", "") != ""
}

// choice returns the index of the option.
func (c *calculation) choice(key string, options []string, standard int) int {
	index := slices.Index(options, c.input(key, "choice", options[standard], options...))
	if index < 0 {
		c.reject(CodeBadValue, key)
		return standard
	}
	return index
}

func (c *calculation) add(key, value string) {
	c.Results = append(c.Results, &CalculatorResult{Key: key, Value: value})
}

func (c *calculation) note(key string, applies bool) {
	if applies {
		c.Notes = append(c.Notes, key)
	}
}

func (c *calculation) length(inches fxp.Int) string {
	return c.entity.SheetSettings.DefaultLengthUnits.Format(fxp.Length(inches))
}

func (c *calculation) roll(d dice.Dice) string {
	return gurps.FormatDice(d, c.entity.SheetSettings.UseModifyingDicePlusAdds)
}

func rounded(value fxp.Int) string {
	return value.Mul(fxp.Hundred).Round().Div(fxp.Hundred).Comma()
}

func (c *calculation) jump() {
	jumper := calculator.JumperFromEntity(c.entity)
	run := c.amount("runningStart", 0)
	penalty := c.extraEffort()
	c.add("highJump", c.length(jumper.HighJump(run, penalty).Max(0)))
	c.add("broadJump", c.length(jumper.BroadJump(run, penalty).Max(0)))
}

func (c *calculation) throw() {
	stats := calculator.ThrowerStatsFromEntity(c.entity)
	weight := c.weight("weight", fxp.Weight(fxp.One))
	thrower := calculator.Thrower{
		Entity:      c.entity,
		ST:          c.amount("st", stats.ST),
		StrikingST:  c.amount("strikingST", stats.StrikingST),
		Throwing:    calculator.ThrowingTiers()[c.choice("throwing", throwingOptions, stats.ThrowingIndex)],
		ThrowingArt: calculator.ThrowingArtTiers()[c.choice("throwingArt", throwingArtOptions, stats.ThrowingArtIndex)],
	}
	result := thrower.Throw(weight, c.extraEffort())
	if result.Distance > 0 {
		c.add(keyDistance, c.length(result.Distance))
		c.add(keyDamage, c.roll(result.Damage))
	}
	c.note("tooHeavy", result.TooHeavy)
}

func (c *calculation) hike() {
	stats := calculator.HikerStatsFromEntity(c.entity)
	hike := calculator.Hike{
		Hiker: calculator.Hiker{
			Move:          c.whole("move", stats.Move, 0, 10_000),
			EnhancedMove:  stats.EnhancedMove,
			Encumbrance:   stats.Encumbrance,
			FP:            c.amount("fp", stats.FP),
			Fitness:       calculator.HikingFitnessChoices()[c.choice("fitness", fitnessOptions, stats.FitnessIndex)],
			RecoverEnergy: calculator.HikingRecoverEnergyChoices()[c.choice("recoverEnergy", recoverEnergyOptions, stats.RecoverEnergyIndex)],
		},
		Terrain: calculator.TerrainChoices()[c.choice("terrain", terrainOptions, slices.Index(terrainOptions, "dirtRoad"))],
		Weather: calculator.WeatherChoices()[c.choice("weather", weatherOptions, 0)],
		Heat:    calculator.HikingHeatChoices()[c.choice("heat", heatOptions, 0)],
		Hours:   c.number("hours", fxp.Eight, 0, fxp.TwentyFour),
	}
	if hike.RoadsCanBeCleared() {
		hike.RoadsAreCleared = c.check("roadsCleared")
	}
	if hike.Terrain.IsSnow || hike.Weather.IsSnow {
		hike.UsingSkis = c.check("skis")
	}
	if hike.Terrain.IsIce || hike.Weather.IsIce {
		hike.UsingSkates = c.check("skates")
	}
	if hike.SuccessfulRoll = c.check("successfulRoll"); hike.SuccessfulRoll {
		hike.ExtraEffortPenalty = c.extraEffort()
	}
	if hike.RestMinutes = c.whole("restMinutes", 0, 0, 24*60); hike.RestMinutes > 0 {
		hike.RestMeal = c.check("restMeal")
		hike.RestExtraFP = c.whole("restExtraFP", 0, 0, 1000)
	}
	units := c.entity.SheetSettings.DefaultLengthUnits
	hike.Metric = units == fxp.Centimeter || units == fxp.Meter || units == fxp.Kilometer
	unit := " mi"
	if hike.Metric {
		unit = " km"
	}
	toCover := c.amount("toCover", 0)
	if c.err != nil {
		return
	}
	day := hike.Day()
	c.add("perDay", rounded(day.Distance)+unit)
	if days, ok := calculator.HikingTimeInDays(toCover, day.Distance); ok && toCover > 0 {
		c.add("days", days.Comma())
	}
	c.add("fpCost", rounded(day.FPCost))
	for _, one := range []struct {
		key   string
		after fxp.Int
	}{{"tiredAfter", day.TiredAfter}, {"outAfter", day.OutAfter}, {"unconsciousAfter", day.UnconsciousAfter}} {
		if one.after > 0 {
			c.add(one.key, one.after.Comma())
		}
	}
	for _, hour := range day.Hours {
		one := &HikingHour{
			Kind:      hourKeys[hour.Kind],
			Condition: conditionKeys[hour.Condition],
			Elapsed:   hour.Elapsed.Comma(),
			FPChange:  hour.FPChange.StringWithSign(),
		}
		if hour.Kind == calculator.MarchHour {
			one.Total = rounded(hour.Total) + unit
		}
		if hike.Hiker.FP > 0 {
			one.FPLeft = hour.FPLeft.Comma()
		}
		c.Hours = append(c.Hours, one)
	}
}

// object also returns the type of damage the object does, after a space.
func (c *calculation) object(prefix string, hp, velocity fxp.Int) (object calculator.CollisionObject, damage string) {
	object = calculator.CollisionObject{
		HP:       c.amount(prefix+keyHP, hp),
		Velocity: c.amount(prefix+keyVelocity, velocity),
	}
	shape := calculator.CollisionShapes()[c.choice(prefix+keyShape, shapeOptions, 0)]
	object.HalfDamage = shape.HalfDamage
	return object, " " + shape.DamageType
}

func (c *calculation) fall() {
	who := calculator.CollisionParticipantFromEntity(c.entity)
	distance := c.amount(keyDistance, fxp.Five)
	controlled := c.check("controlled")
	surface := calculator.CollisionSurfaces()[c.choice("surface", surfaceOptions, 0)]
	gravity := c.number("gravity", fxp.One, 0, fxp.Thousand)
	pressure := c.number("pressure", fxp.One, 0, fxp.Thousand)
	terminal := calculator.TerminalVelocityChoices()[c.choice("terminal", terminalOptions, 0)]
	mover := calculator.CollisionObject{HP: c.amount(keyHP, who.HP)}
	result := calculator.Fall(distance, gravity, terminal.BaseVelocity, pressure, controlled)
	mover.Velocity = result.Velocity
	c.add(keyVelocity, result.Velocity.Comma())
	c.add(keyDamage, c.roll(calculator.CollisionDamageDice(calculator.ImmovableCollisionDice(mover, surface.Hard)))+" cr")
	c.note("terminalReached", result.TerminalLimited)
	c.note("vacuum", result.Vacuum)
	c.note("elastic", surface.Elastic)
	c.note("water", surface.Water)
	c.note("fallArmor", who.ArmorDR > 0)
}

func (c *calculation) collision() {
	who := calculator.CollisionParticipantFromEntity(c.entity)
	angle := calculator.CollisionAngleChoices()[c.choice("angle", angleOptions, 0)]
	striker, strikerType := c.object("own_", who.HP, who.Velocity)
	struck, struckType := c.object("other_", fxp.Ten, 0)
	result := calculator.Collision(angle.Angle, striker, struck)
	c.add(keyVelocity, result.Velocity.Comma())
	c.add("damageToOther", c.roll(calculator.CollisionDamageDice(result.StrikerDice))+strikerType)
	c.add("damageToOwn", c.roll(calculator.CollisionDamageDice(result.StruckDice))+struckType)
	c.note("ownCapped", result.StrikerCapped)
	c.note("otherCapped", result.StruckCapped)
}

// injury adds what gets through the DR.
func (c *calculation) injury(d dice.Dice, divisor fxp.Int, dr int) {
	least, average, most := calculator.DividedDamage(d, divisor)
	c.add("damageRange", strconv.Itoa(least)+"–"+strconv.Itoa(most)+" (⌀ "+strconv.Itoa(average)+")")
	c.add("penetrating", strconv.Itoa(max(0, least-dr))+"–"+strconv.Itoa(max(0, most-dr))+
		" (⌀ "+strconv.Itoa(max(0, average-dr))+")")
}

func (c *calculation) explosion() {
	target := calculator.BlastTargetFromEntity(c.entity, "cr", nil)
	blast := c.dice("blast", "6d")
	fragments := c.dice("fragments", "")
	situation := calculator.BlastSituation(c.choice("situation", situationOptions, 0))
	var distance fxp.Int
	if situation == calculator.CaughtInBlast {
		distance = c.amount(keyDistance, fxp.Two)
	}
	environment := calculator.ExplosionEnvironmentChoices()[c.choice("environment", environmentOptions, 0)]
	var posture calculator.TargetPostureChoice
	airburst := false
	hasFragments := calculator.DiceOfDamage(fragments) > 0
	if hasFragments {
		posture = calculator.TargetPostureChoices()[c.choice("posture", postureOptions, 0)]
		airburst = c.check("airburst")
	}
	standardDR := target.DR
	if situation == calculator.ThrewSelfOnExplosive {
		standardDR = target.TorsoDR
	}
	dr := 0
	if situation != calculator.ExplosiveInsideTarget {
		dr = c.whole(keyDR, standardDR, 0, 10_000)
	}
	if c.err != nil {
		return
	}
	c.add("blastRadius", strconv.Itoa(calculator.CollateralDamageRadius(blast)))
	divisor, reach := calculator.BlastDivisor(blast, situation, environment.Environment, distance)
	switch {
	case reach == calculator.BlastOutOfRange:
		c.note("outOfBlast", true)
	case situation == calculator.ThrewSelfOnExplosive:
		_, _, most := calculator.DividedDamage(blast, divisor)
		c.add(keyDamage, strconv.Itoa(most))
		c.add("penetrating", strconv.Itoa(max(0, most-dr)))
		c.add("coverDR", strconv.Itoa(calculator.CoverDRFromBody(target.TorsoDR, target.HP)))
	default:
		c.add("divisor", rounded(divisor))
		c.injury(blast, divisor, dr)
	}
	c.note("inside", situation == calculator.ExplosiveInsideTarget)
	if hasFragments {
		result := calculator.Fragmentation(fragments, situation, posture.Posture, distance, target.SM, airburst)
		c.add("fragmentRadius", strconv.Itoa(result.Radius))
		if !result.Automatic && !result.OutOfRange {
			c.add("fragmentSkill", strconv.Itoa(result.Skill))
		}
		c.note("fragmentsHit", result.Automatic)
		c.note("outOfFragments", result.OutOfRange)
		c.note("halfExposed", result.HalfExposed)
	}
}

func (c *calculation) area() {
	target := calculator.BlastTargetFromEntity(c.entity, "", nil)
	damage := c.dice(keyDamage, "6d")
	cone := c.choice("form", []string{"area", "cone"}, 0) == 1
	distance := c.amount(keyDistance, fxp.Two)
	var spread fxp.Int
	if cone {
		spread = calculator.ConeWidth(distance, c.amount("maxRange", fxp.Hundred), c.amount("maxWidth", fxp.Five))
		c.add("coneWidth", rounded(spread))
	} else {
		spread = calculator.AreaDamageDivisor(distance)
	}
	dissipates := c.check("dissipates")
	resisted := false
	if dissipates {
		resisted = c.check("htResisted")
	}
	dr := c.whole(keyDR, target.DR, 0, 10_000)
	divisor, bonus := calculator.DissipationDivisor(spread, dissipates, resisted)
	if bonus > 0 {
		c.add("htBonus", "+"+rounded(bonus))
	}
	if divisor > fxp.One {
		c.add("divisor", rounded(divisor))
	}
	c.injury(damage, divisor, dr)
}

func (c *calculation) demolition() {
	options := make([]string, len(calculator.ExplosiveTypes))
	standard := 0
	for i, one := range calculator.ExplosiveTypes {
		options[i] = "TL" + strconv.Itoa(one.TL) + " " + one.Name + " (REF " + one.REF.Comma() + ")"
		if one.Name == "TNT" {
			standard = i
		}
	}
	ref := calculator.ExplosiveTypes[c.choice("explosive", options, standard)].REF
	units := c.entity.SheetSettings.DefaultWeightUnits
	if c.choice("find", []string{"blast", "weight"}, 0) == 0 {
		n := calculator.BlastForExplosive(fxp.Int(c.weight("weight", fxp.Weight(fxp.One))), ref)
		c.add(keyDamage, "6d×"+rounded(n)+" cr ex")
		return
	}
	n := c.amount("multiplier", fxp.One)
	c.add(keyDamage, "6d×"+rounded(n)+" cr ex")
	c.add("explosiveWeight", units.Format(fxp.Weight(calculator.ExplosiveForBlast(n, ref))))
}

func (c *calculation) scatter() {
	margin := c.whole(keyMargin, 1, 0, 1000)
	distance := c.amount(keyDistance, fxp.Ten)
	yards, capped := calculator.ScatterDistance(margin, distance, c.check("squared"))
	c.add("scatter", yards.Comma())
	c.note("scatterCapped", capped)
	c.note("scatterDirection", yards > 0)
}
