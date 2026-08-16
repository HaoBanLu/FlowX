package business

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"flowx/backend/internal/routing"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

func (h *Handler) registerRuleRoutes(r *gin.RouterGroup) {
	r.POST("/rule-sets", h.createRule)
	r.GET("/rule-sets", h.listRules)
	r.POST("/rule-sets/:id/versions", h.createRuleVersion)
	r.POST("/rule-sets/:id/publish", h.publishRule)
	r.POST("/rule-sets/:id/status", h.ruleStatus)
	r.DELETE("/rule-sets/:id", h.deleteRule)
	r.POST("/rule-sets/test", h.testRule)
}
func (h *Handler) ruleStatus(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_rule_sets SET status=$2,updated_at=now()WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "rule_set.status", "rule_set", id)
	ok(c, gin.H{"id": id, "status": in.Status})
}
func (h *Handler) deleteRule(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var refs int64
	var published *int
	if notFound(c, h.db.QueryRow(c, `SELECT published_version,(SELECT count(*) FROM fx_tracking_links WHERE rule_set_id=$1)FROM fx_rule_sets WHERE id=$1`, id).Scan(&published, &refs)) {
		return
	}
	if published != nil || refs > 0 {
		c.JSON(409, gin.H{"code": "RULE_SET_IN_USE", "data": gin.H{"links": refs, "published": published != nil}})
		return
	}
	tag, err := h.db.Exec(c, `DELETE FROM fx_rule_sets WHERE id=$1`, id)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "rule_set.delete", "rule_set", id)
	c.Status(204)
}
func (h *Handler) createRule(c *gin.Context) {
	var in struct {
		Name   string          `json:"name" binding:"required,max=160"`
		Config routing.RuleSet `json:"config" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	if err := routing.Validate(in.Config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_RULE", "message": err.Error()})
		return
	}
	raw, _ := json.Marshal(in.Config)
	sum := sha256.Sum256(raw)
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err := h.db.QueryRow(c, `WITH r AS(INSERT INTO fx_rule_sets(name)VALUES($1)RETURNING id)INSERT INTO fx_rule_set_versions(rule_set_id,version,config,config_hash,status,created_by)SELECT id,1,$2,$3,'draft',$4 FROM r RETURNING rule_set_id`, in.Name, raw, hex.EncodeToString(sum[:]), u.ID).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "rule_set.create", "rule_set", id)
	created(c, gin.H{"id": id, "version": 1})
}
func (h *Handler) listRules(c *gin.Context) {
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_rule_sets`).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT r.id,r.name,r.status,r.published_version,COALESCE(v.version,0),COALESCE(v.config,'{}') FROM fx_rule_sets r LEFT JOIN LATERAL(SELECT version,config FROM fx_rule_set_versions WHERE rule_set_id=r.id ORDER BY version DESC LIMIT 1)v ON true ORDER BY r.created_at DESC,r.id DESC LIMIT $1 OFFSET $2`, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var name, status string
		var published *int
		var version int
		var cfg []byte
		if rows.Scan(&id, &name, &status, &published, &version, &cfg) == nil {
			var v any
			_ = json.Unmarshal(cfg, &v)
			items = append(items, gin.H{"id": id, "name": name, "status": status, "published_version": published, "latest_version": version, "config": v})
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) createRuleVersion(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var cfg routing.RuleSet
	if !bind(c, &cfg) {
		return
	}
	if err := routing.Validate(cfg); err != nil {
		c.JSON(400, gin.H{"code": "INVALID_RULE", "message": err.Error()})
		return
	}
	raw, _ := json.Marshal(cfg)
	sum := sha256.Sum256(raw)
	u := auth.CurrentUser(c)
	var version int
	err := h.db.QueryRow(c, `INSERT INTO fx_rule_set_versions(rule_set_id,version,config,config_hash,status,created_by)SELECT $1,COALESCE(max(version),0)+1,$2,$3,'draft',$4 FROM fx_rule_set_versions WHERE rule_set_id=$1 RETURNING version`, id, raw, hex.EncodeToString(sum[:]), u.ID).Scan(&version)
	if dbError(c, err) {
		return
	}
	h.log(c, "rule_set.version_create", "rule_set", id)
	created(c, gin.H{"id": id, "version": version})
}
func (h *Handler) publishRule(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Version int `json:"version" binding:"required,min=1"`
	}
	if !bind(c, &in) {
		return
	}
	u := auth.CurrentUser(c)
	tx, err := h.db.Begin(c)
	if dbError(c, err) {
		return
	}
	defer tx.Rollback(c)
	var hash string
	var cfg []byte
	if err = tx.QueryRow(c, `SELECT config_hash,config FROM fx_rule_set_versions WHERE rule_set_id=$1 AND version=$2 FOR UPDATE`, id, in.Version).Scan(&hash, &cfg); err != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	var parsed routing.RuleSet
	if json.Unmarshal(cfg, &parsed) != nil || routing.Validate(parsed) != nil {
		c.JSON(409, gin.H{"code": "INVALID_RULE"})
		return
	}
	_, err = tx.Exec(c, `UPDATE fx_rule_set_versions SET status=CASE WHEN version=$2 THEN 'published' ELSE 'superseded' END,published_at=CASE WHEN version=$2 THEN now() ELSE published_at END WHERE rule_set_id=$1`, id, in.Version)
	if err == nil {
		_, err = tx.Exec(c, `UPDATE fx_rule_sets SET status='active',published_version=$2,updated_at=now()WHERE id=$1`, id, in.Version)
	}
	if err == nil {
		_, err = tx.Exec(c, `INSERT INTO fx_config_publications(resource_type,resource_id,version,config_hash,status,created_by)VALUES('rule_set',$1,$2,$3,'published',$4)ON CONFLICT(resource_type,resource_id,version)DO NOTHING`, id, in.Version, hash, u.ID)
	}
	if err != nil || tx.Commit(c) != nil {
		c.JSON(409, gin.H{"code": "PUBLISH_FAILED"})
		return
	}
	h.log(c, "rule_set.publish", "rule_set", id)
	snapshot := map[string]any{"schema_version": 1, "resource_type": "rule_set", "resource_id": id, "version": in.Version, "config_hash": hash, "published_at": time.Now().UTC(), "config": parsed}
	payload, _ := json.Marshal(snapshot)
	_ = h.redis.Set(c, fmt.Sprintf("fx:config:ruleset:%s:%d", id, in.Version), payload, 0).Err()
	_ = h.redis.Set(c, "fx:config:ruleset:"+id.String()+":current", in.Version, 0).Err()
	if h.kafka != nil {
		h.kafka.Produce(context.Background(), &kgo.Record{Topic: "config.events.v1", Key: []byte(id.String()), Value: payload}, nil)
	}
	ok(c, gin.H{"id": id, "version": in.Version, "config_hash": hash})
}
func (h *Handler) testRule(c *gin.Context) {
	var in struct {
		Config   routing.RuleSet `json:"config"`
		Context  routing.Context `json:"context"`
		Sequence uint64          `json:"sequence"`
	}
	if !bind(c, &in) {
		return
	}
	if err := routing.Validate(in.Config); err != nil {
		c.JSON(400, gin.H{"code": "INVALID_RULE", "message": err.Error()})
		return
	}
	ok(c, routing.Evaluate(in.Config, in.Context, in.Sequence))
}
