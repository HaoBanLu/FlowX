package routing

import (
	"errors"
	"hash/fnv"
	"sort"
	"strings"
	"time"
)

type Context struct {
	Country, Device, OS, Browser, Referer, Network, SubjectID string
	Now                                                       time.Time
}

type Condition struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}
type Destination struct {
	ID       string `json:"id"`
	URL      string `json:"url"`
	Weight   int    `json:"weight"`
	Priority int    `json:"priority"`
	Enabled  bool   `json:"enabled"`
	Healthy  bool   `json:"healthy"`
}
type Stream struct {
	Name         string        `json:"name"`
	Conditions   []Condition   `json:"conditions"`
	Destinations []Destination `json:"destinations"`
	Selector     string        `json:"selector"`
}
type RuleSet struct {
	Streams     []Stream `json:"streams"`
	FallbackURL string   `json:"fallback_url"`
}
type Decision struct {
	Destination *Destination
	Stream      string
	Candidates  []string
	Rejected    []string
	FallbackURL string
}

var fields = map[string]func(Context) string{
	"country": func(c Context) string { return c.Country }, "device": func(c Context) string { return c.Device },
	"os": func(c Context) string { return c.OS }, "browser": func(c Context) string { return c.Browser },
	"referer": func(c Context) string { return c.Referer }, "network": func(c Context) string { return c.Network },
}

func Validate(r RuleSet) error {
	if len(r.Streams) > 100 {
		return errors.New("too many streams")
	}
	for _, s := range r.Streams {
		if s.Selector != "waterfall" && s.Selector != "weighted" && s.Selector != "round_robin" {
			return errors.New("unsupported selector")
		}
		for _, c := range s.Conditions {
			if fields[c.Field] == nil {
				return errors.New("unsupported field")
			}
			switch c.Operator {
			case "eq", "neq", "in", "not_in", "exists", "not_exists":
			default:
				return errors.New("unsupported operator")
			}
		}
		for _, d := range s.Destinations {
			if d.ID == "" || d.URL == "" || d.Weight < 0 {
				return errors.New("invalid destination")
			}
		}
	}
	return nil
}

func Evaluate(r RuleSet, c Context, sequence uint64) Decision {
	for _, s := range r.Streams {
		if !matches(s.Conditions, c) {
			continue
		}
		eligible := make([]Destination, 0, len(s.Destinations))
		candidates := make([]string, 0, len(s.Destinations))
		rejected := []string{}
		for _, d := range s.Destinations {
			if !d.Enabled {
				rejected = append(rejected, d.ID+":disabled")
				continue
			}
			if !d.Healthy {
				rejected = append(rejected, d.ID+":unhealthy")
				continue
			}
			eligible = append(eligible, d)
			candidates = append(candidates, d.ID)
		}
		if len(eligible) == 0 {
			return Decision{Stream: s.Name, Candidates: candidates, Rejected: rejected, FallbackURL: r.FallbackURL}
		}
		d := selectDestination(eligible, s.Selector, c.SubjectID, sequence)
		return Decision{Destination: &d, Stream: s.Name, Candidates: candidates, Rejected: rejected, FallbackURL: r.FallbackURL}
	}
	return Decision{FallbackURL: r.FallbackURL}
}

func matches(cs []Condition, c Context) bool {
	for _, x := range cs {
		v := strings.ToLower(fields[x.Field](c))
		found := false
		for _, want := range x.Values {
			if v == strings.ToLower(want) {
				found = true
				break
			}
		}
		switch x.Operator {
		case "eq", "in":
			if !found {
				return false
			}
		case "neq", "not_in":
			if found {
				return false
			}
		case "exists":
			if v == "" {
				return false
			}
		case "not_exists":
			if v != "" {
				return false
			}
		}
	}
	return true
}
func selectDestination(ds []Destination, mode, subject string, sequence uint64) Destination {
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].Priority < ds[j].Priority })
	if mode == "waterfall" {
		return ds[0]
	}
	if mode == "round_robin" {
		return ds[sequence%uint64(len(ds))]
	}
	total := 0
	for _, d := range ds {
		total += d.Weight
	}
	if total <= 0 {
		return ds[0]
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(subject))
	slot := int((h.Sum64() + sequence) % uint64(total))
	for _, d := range ds {
		slot -= d.Weight
		if slot < 0 {
			return d
		}
	}
	return ds[len(ds)-1]
}
