package policy

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"

	"mira-stream/api/internal/sites"
)

const (
	explorationRate = 0.05
	confidence      = 0.95
	priorDecisions  = 10
)

type Sums struct {
	Decisions     int
	Weight        float64
	WeightSquares float64
	Purchases     float64
	Expected      float64
	Squares       float64
}

type Evidence struct {
	Decisions int
	Size      float64
	Purchases float64
	Expected  float64
	Squares   float64
}

type Pair struct {
	Segment     string
	Rules       string
	Alternative string
}

type Comparison struct {
	Rules       Evidence
	Alternative Evidence
	RulesChoice bool
}

type Comparisons map[Pair]Comparison

type Option struct {
	Type              string  `json:"type"`
	Decisions         int     `json:"decisions"`
	Rate              float64 `json:"rate"`
	ExpectedRate      float64 `json:"expected_rate"`
	RulesDecisions    int     `json:"rules_decisions"`
	RulesRate         float64 `json:"rules_rate"`
	RulesExpectedRate float64 `json:"rules_expected_rate"`
	Gain              float64 `json:"gain"`
	Chance            float64 `json:"chance"`
}

type Situation struct {
	Segment      string   `json:"segment"`
	Rules        string   `json:"rules"`
	Preferred    string   `json:"preferred"`
	Alternatives []Option `json:"alternatives"`
}

func (s Sums) Plus(other Sums) Sums {
	return Sums{
		Decisions:     s.Decisions + other.Decisions,
		Weight:        s.Weight + other.Weight,
		WeightSquares: s.WeightSquares + other.WeightSquares,
		Purchases:     s.Purchases + other.Purchases,
		Expected:      s.Expected + other.Expected,
		Squares:       s.Squares + other.Squares,
	}
}

func (s Sums) Evidence() Evidence {
	if s.Weight == 0 {
		return Evidence{Decisions: s.Decisions}
	}
	size := s.Weight * s.Weight / s.WeightSquares
	scale := size / s.Weight
	return Evidence{Decisions: s.Decisions, Size: size, Purchases: scale * s.Purchases, Expected: scale * s.Expected, Squares: scale * s.Squares}
}

func (e Evidence) Plus(other Evidence) Evidence {
	return Evidence{
		Decisions: e.Decisions + other.Decisions,
		Size:      e.Size + other.Size,
		Purchases: e.Purchases + other.Purchases,
		Expected:  e.Expected + other.Expected,
		Squares:   e.Squares + other.Squares,
	}
}

func (e Evidence) Rate() float64 {
	if e.Size == 0 {
		return 0
	}
	return e.Purchases / e.Size
}

func (e Evidence) ExpectedRate() float64 {
	if e.Size == 0 {
		return 0
	}
	return e.Expected / e.Size
}

func (e Evidence) belief(start, second float64) (float64, float64) {
	size := e.Size + priorDecisions
	mean := (e.Purchases - e.Expected + priorDecisions*start) / size
	return mean, ((e.Squares+priorDecisions*second)/size - mean*mean) / (size + 1)
}

func (c Comparison) estimate() (float64, float64) {
	size := c.Rules.Size + c.Alternative.Size
	if c.Rules.Size == 0 || c.Alternative.Size == 0 {
		return 0, 0
	}
	start := (c.Rules.Purchases - c.Rules.Expected + c.Alternative.Purchases - c.Alternative.Expected) / size
	second := (c.Rules.Squares + c.Alternative.Squares) / size
	rulesMean, rulesVariance := c.Rules.belief(start, second)
	mean, variance := c.Alternative.belief(start, second)
	return mean - rulesMean, variance + rulesVariance
}

func (c Comparison) Gain() float64 {
	gain, _ := c.estimate()
	return gain
}

func (c Comparison) Chance() float64 {
	gain, variance := c.estimate()
	if variance <= 0 {
		return 0.5
	}
	return 0.5 * math.Erfc(-gain/math.Sqrt(2*variance))
}

func (comparisons Comparisons) Preferred(segment string, eligible []string) string {
	rules, alternatives := eligible[0], eligible[1:]
	needed := 1 - (1-confidence)/float64(len(alternatives))
	preferred, best := rules, 0.0
	for _, alternative := range alternatives {
		comparison := comparisons[Pair{Segment: segment, Rules: rules, Alternative: alternative}]
		if gain := comparison.Gain(); comparison.Chance() >= needed && (preferred == rules || gain > best) {
			preferred, best = alternative, gain
		}
	}
	return preferred
}

func (comparisons Comparisons) Situations() []Situation {
	alternatives := map[Pair][]string{}
	for pair, comparison := range comparisons {
		if comparison.RulesChoice {
			situation := Pair{Segment: pair.Segment, Rules: pair.Rules}
			alternatives[situation] = append(alternatives[situation], pair.Alternative)
		}
	}

	situations := make([]Situation, 0, len(alternatives))
	for situation, others := range alternatives {
		slices.Sort(others)
		options := make([]Option, len(others))
		for i, alternative := range others {
			comparison := comparisons[Pair{Segment: situation.Segment, Rules: situation.Rules, Alternative: alternative}]
			options[i] = Option{
				Type:              alternative,
				Decisions:         comparison.Alternative.Decisions,
				Rate:              comparison.Alternative.Rate(),
				ExpectedRate:      comparison.Alternative.ExpectedRate(),
				RulesDecisions:    comparison.Rules.Decisions,
				RulesRate:         comparison.Rules.Rate(),
				RulesExpectedRate: comparison.Rules.ExpectedRate(),
				Gain:              comparison.Gain(),
				Chance:            comparison.Chance(),
			}
		}
		situations = append(situations, Situation{
			Segment:      situation.Segment,
			Rules:        situation.Rules,
			Preferred:    comparisons.Preferred(situation.Segment, append([]string{situation.Rules}, others...)),
			Alternatives: options,
		})
	}
	slices.SortFunc(situations, func(a, b Situation) int {
		return cmp.Or(cmp.Compare(a.Segment, b.Segment), cmp.Compare(a.Rules, b.Rules))
	})
	return situations
}

func choose(selection string, eligible []string, segment string, comparisons Comparisons, rng *rand.Rand) (string, float64) {
	uniform := 1 / float64(len(eligible))
	switch selection {
	case sites.SelectionRandom:
		return eligible[rng.IntN(len(eligible))], uniform
	case sites.SelectionBandit:
		preferred := comparisons.Preferred(segment, eligible)
		if rng.Float64() < explorationRate {
			if tried := eligible[rng.IntN(len(eligible))]; tried != preferred {
				return tried, explorationRate * uniform
			}
		}
		return preferred, 1 - explorationRate + explorationRate*uniform
	default:
		return eligible[0], 1
	}
}
