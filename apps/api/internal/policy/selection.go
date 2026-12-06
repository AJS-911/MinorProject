package policy

import (
	"math"
	"math/rand/v2"
	"strings"

	"mira-stream/api/internal/sites"
)

const (
	explorationRate = 0.05
	propensityDraws = 200
	priorStrength   = 10
)

type Arm struct {
	Decisions   int `json:"decisions"`
	Conversions int `json:"conversions"`
}

type Arms map[string]Arm

type belief struct {
	alpha float64
	beta  float64
}

func ArmKey(segment, interventionType string) string {
	return segment + "|" + interventionType
}

func (arms Arms) Expected(segment, interventionType string) float64 {
	b := arms.beliefs(segment, []string{interventionType})[0]
	return b.alpha / (b.alpha + b.beta)
}

func (arms Arms) beliefs(segment string, eligible []string) []belief {
	var overall Arm
	byAction := make(map[string]Arm, len(eligible))
	for key, arm := range arms {
		overall = overall.plus(arm)
		if _, interventionType, ok := strings.Cut(key, "|"); ok {
			byAction[interventionType] = byAction[interventionType].plus(arm)
		}
	}

	beliefs := make([]belief, len(eligible))
	for i, interventionType := range eligible {
		prior := byAction[interventionType]
		if prior.Decisions == 0 {
			prior = overall
		}
		strength, mean := math.Min(priorStrength, float64(prior.Decisions)), 0.0
		if prior.Decisions > 0 {
			mean = float64(prior.Conversions) / float64(prior.Decisions)
		}
		arm := arms[ArmKey(segment, interventionType)]
		beliefs[i] = belief{
			alpha: 1 + strength*mean + float64(arm.Conversions),
			beta:  1 + strength*(1-mean) + float64(arm.Decisions-arm.Conversions),
		}
	}
	return beliefs
}

func (a Arm) plus(other Arm) Arm {
	return Arm{Decisions: a.Decisions + other.Decisions, Conversions: a.Conversions + other.Conversions}
}

func choose(selection string, eligible []string, segment string, arms Arms, rng *rand.Rand) (string, float64) {
	switch selection {
	case sites.SelectionRandom:
		return eligible[rng.IntN(len(eligible))], 1 / float64(len(eligible))
	case sites.SelectionBandit:
		return thompson(eligible, arms.beliefs(segment, eligible), rng)
	default:
		return eligible[0], 1
	}
}

func thompson(eligible []string, beliefs []belief, rng *rand.Rand) (string, float64) {
	wins := make([]int, len(eligible))
	for range propensityDraws {
		wins[sampleWinner(beliefs, rng)]++
	}

	chosen := sampleWinner(beliefs, rng)
	if rng.Float64() < explorationRate {
		chosen = rng.IntN(len(eligible))
	}
	uniform := 1 / float64(len(eligible))
	return eligible[chosen], explorationRate*uniform + (1-explorationRate)*float64(wins[chosen])/propensityDraws
}

func sampleWinner(beliefs []belief, rng *rand.Rand) int {
	best, bestValue := 0, -1.0
	for i, b := range beliefs {
		if value := sampleBeta(rng, b.alpha, b.beta); value > bestValue {
			best, bestValue = i, value
		}
	}
	return best
}

func sampleBeta(rng *rand.Rand, a, b float64) float64 {
	x := sampleGamma(rng, a)
	return x / (x + sampleGamma(rng, b))
}

func sampleGamma(rng *rand.Rand, shape float64) float64 {
	d := shape - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := rng.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		if math.Log(rng.Float64()) < 0.5*x*x+d-d*v+d*math.Log(v) {
			return d * v
		}
	}
}
