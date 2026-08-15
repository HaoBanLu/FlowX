package optimizer

import (
	"math"
	"sort"
)

type Candidate struct {
	ID           string  `json:"id"`
	Clicks       int64   `json:"clicks"`
	Conversions  int64   `json:"conversions"`
	Revenue      float64 `json:"revenue"`
	Cost         float64 `json:"cost"`
	RejectedRate float64 `json:"rejected_rate"`
	RiskRate     float64 `json:"risk_rate"`
	LockedWeight *int    `json:"locked_weight,omitempty"`
}
type Config struct {
	ExplorationPercent int            `json:"exploration_percent"`
	MinPercent         int            `json:"min_percent"`
	MaxPercent         int            `json:"max_percent"`
	MinSample          int64          `json:"min_sample"`
	MaxChangePercent   int            `json:"max_change_percent"`
	Previous           map[string]int `json:"previous"`
}
type Suggestion struct {
	Weights map[string]int     `json:"weights"`
	Scores  map[string]float64 `json:"scores"`
	Reason  string             `json:"reason"`
}

func Suggest(in []Candidate, c Config) Suggestion {
	out := Suggestion{Weights: map[string]int{}, Scores: map[string]float64{}, Reason: "expected_valid_profit"}
	if len(in) == 0 {
		return out
	}
	if c.ExplorationPercent < 0 {
		c.ExplorationPercent = 0
	}
	if c.ExplorationPercent > 50 {
		c.ExplorationPercent = 50
	}
	if c.MaxPercent <= 0 {
		c.MaxPercent = 100
	}
	locked := 0
	available := 100
	for _, x := range in {
		if x.LockedWeight != nil {
			w := clamp(*x.LockedWeight, 0, 100)
			out.Weights[x.ID] = w
			locked += w
		}
	}
	available -= locked
	if available < 0 {
		available = 0
	}
	active := []Candidate{}
	totalScore := 0.0
	for _, x := range in {
		if x.LockedWeight != nil {
			continue
		}
		confidence := math.Min(1, float64(x.Clicks)/float64(max64(c.MinSample, 1)))
		cvr := (float64(x.Conversions) + 1) / (float64(x.Clicks) + 20)
		margin := x.Revenue - x.Cost
		score := math.Max(0.000001, margin*cvr*(1-x.RejectedRate)*(1-x.RiskRate)*(0.25+0.75*confidence))
		out.Scores[x.ID] = score
		totalScore += score
		active = append(active, x)
	}
	if len(active) == 0 {
		return out
	}
	explore := available * c.ExplorationPercent / 100
	baseExplore := explore / len(active)
	remaining := available - baseExplore*len(active)
	keys := make([]string, 0, len(active))
	for _, x := range active {
		w := baseExplore + int(math.Round(float64(remaining)*out.Scores[x.ID]/totalScore))
		w = clamp(w, c.MinPercent, c.MaxPercent)
		if prev, ok := c.Previous[x.ID]; ok && c.MaxChangePercent > 0 {
			w = clamp(w, prev-c.MaxChangePercent, prev+c.MaxChangePercent)
		}
		out.Weights[x.ID] = w
		keys = append(keys, x.ID)
	}
	normalize(out.Weights, keys, 100)
	return out
}
func normalize(m map[string]int, keys []string, target int) {
	sum := 0
	for _, v := range m {
		sum += v
	}
	sort.Strings(keys)
	for sum < target && len(keys) > 0 {
		m[keys[sum%len(keys)]]++
		sum++
	}
	for sum > target && len(keys) > 0 {
		k := keys[sum%len(keys)]
		if m[k] > 0 {
			m[k]--
			sum--
		} else {
			break
		}
	}
}
func clamp(v, a, b int) int {
	if v < a {
		return a
	}
	if v > b {
		return b
	}
	return v
}
func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
