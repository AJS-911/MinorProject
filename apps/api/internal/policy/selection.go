package policy

import (
	"math"
	"math/rand/v2"

	"mira-stream/api/internal/sites"
)

const (
	explorationRate = 0.05
	propensityDraws = 200
)

type Arm struct {
	Decisions   int `json:"decisions"`
	Conversions int `json:"conversions"`
}

type Arms map[string]Arm

func ArmKey(segment, interventionType string) string {
	return segment + "|" + interventionType
}

func choose(selection string, eligible []string, segment string, arms Arms, rng *rand.Rand) (string, float64) {
	switch selection {
	case sites.SelectionRandom:
		return eligible[rng.IntN(len(eligible))], 1 / float64(len(eligible))
	case sites.SelectionBandit:
		return thompson(eligible, segment, arms, rng)
	default:
		return eligible[0], 1
	}
}

func thompson(eligible []string, segment string, arms Arms, rng *rand.Rand) (string, float64) {
	wins := make(map[string]int, len(eligible))
	for range propensityDraws {
		wins[sampleWinner(eligible, segment, arms, rng)]++
	}

	chosen := sampleWinner(eligible, segment, arms, rng)
	if rng.Float64() < explorationRate {
		chosen = eligible[rng.IntN(len(eligible))]
	}
	uniform := 1 / float64(len(eligible))
	return chosen, explorationRate*uniform + (1-explorationRate)*float64(wins[chosen])/propensityDraws
}

func sampleWinner(eligible []string, segment string, arms Arms, rng *rand.Rand) string {
	best, bestValue := eligible[0], -1.0
	for _, interventionType := range eligible {
		arm := arms[ArmKey(segment, interventionType)]
		value := sampleBeta(rng, float64(1+arm.Conversions), float64(1+arm.Decisions-arm.Conversions))
		if value > bestValue {
			best, bestValue = interventionType, value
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
