package business

import (
	"encoding/json"
	"flowx/backend/internal/optimizer"
	"flowx/backend/internal/routing"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"time"
)

func (h *Handler) registerOptimizerRoutes(r *gin.RouterGroup) {
	r.POST("/optimizer/suggest", func(c *gin.Context) {
		var in struct {
			Candidates []optimizer.Candidate `json:"candidates"`
			Config     optimizer.Config      `json:"config"`
		}
		if !bind(c, &in) {
			return
		}
		ok(c, optimizer.Suggest(in.Candidates, in.Config))
	})
	r.GET("/optimizer/rule-sets/:id/suggest", h.suggestRuleSet)
}

func (h *Handler) suggestRuleSet(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var raw []byte
	if h.db.QueryRow(c, `SELECT v.config FROM fx_rule_sets r JOIN fx_rule_set_versions v ON v.rule_set_id=r.id AND v.version=r.published_version WHERE r.id=$1`, id).Scan(&raw) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	var rule routing.RuleSet
	if json.Unmarshal(raw, &rule) != nil {
		c.JSON(409, gin.H{"code": "INVALID_RULE"})
		return
	}
	seen := map[string]bool{}
	candidates := []optimizer.Candidate{}
	from := time.Now().UTC().Add(-24 * time.Hour)
	for _, stream := range rule.Streams {
		for _, dest := range stream.Destinations {
			if seen[dest.ID] {
				continue
			}
			seen[dest.ID] = true
			if _, err := uuid.Parse(dest.ID); err != nil {
				continue
			}
			x := optimizer.Candidate{ID: dest.ID}
			var clickRevenue, clickCost, conversionRevenue, conversionCost float64
			var risky uint64
			if h.ch != nil {
				_ = h.ch.QueryRowContext(c, `SELECT count(),toFloat64(sum(revenue)),toFloat64(sum(cost)),countIf(risk_score>=70)FROM click_events WHERE destination_id=toUUID(?)AND event_time>=?`, dest.ID, from).Scan(&x.Clicks, &clickRevenue, &clickCost, &risky)
				_ = h.ch.QueryRowContext(c, `SELECT uniqExact(c.conversion_id),toFloat64(sumIf(c.amount,c.status='approved')),toFloat64(sumIf(c.payout,c.status='approved'))FROM conversion_events c INNER JOIN click_attribution_index a ON a.click_id=c.click_id WHERE a.destination_id=toUUID(?)AND c.event_time>=?`, dest.ID, from).Scan(&x.Conversions, &conversionRevenue, &conversionCost)
			}
			x.Revenue = clickRevenue + conversionRevenue
			x.Cost = clickCost + conversionCost
			if x.Clicks > 0 {
				x.RiskRate = float64(risky) / float64(x.Clicks)
			}
			candidates = append(candidates, x)
		}
	}
	cfg := optimizer.Config{ExplorationPercent: 10, MinPercent: 5, MaxPercent: 80, MinSample: 100, MaxChangePercent: 10}
	suggestion := optimizer.Suggest(candidates, cfg)
	ok(c, gin.H{"rule_set_id": id, "window_from": from, "candidates": candidates, "suggestion": suggestion, "mode": "recommendation_only"})
}
