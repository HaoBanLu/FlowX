package business

import (
	"crypto/sha256"
	"net/http"
	"strconv"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) registerRiskRoutes(r *gin.RouterGroup) {
	r.POST("/risk-lists", h.createRisk)
	r.GET("/risk-lists", h.listRisk)
	r.PATCH("/risk-lists/:id", h.updateRisk)
	r.DELETE("/risk-lists/:id", h.deleteRisk)
	r.GET("/risk/events", h.listRiskEvents)
	r.POST("/risk/events/:click_id/review", h.reviewRiskEvent)
}
func (h *Handler) updateRisk(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Reason    string     `json:"reason" binding:"required,max=500"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_risk_lists SET reason=$2,expires_at=$3 WHERE id=$1`, id, in.Reason, in.ExpiresAt)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "risk_list.update", "risk_list", id)
	ok(c, gin.H{"id": id})
}

func riskPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 || page > 500 {
		page = 1
	}
	if size < 10 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func (h *Handler) listRiskEvents(c *gin.Context) {
	page, size := riskPage(c)
	channel, offer, reason := c.Query("channel_id"), c.Query("offer_id"), c.Query("reason")
	minRisk, _ := strconv.Atoi(c.DefaultQuery("min_risk", "70"))
	if minRisk < 0 || minRisk > 100 {
		minRisk = 70
	}
	from := time.Now().UTC().Add(-24 * time.Hour)
	to := time.Now().UTC()
	if value, err := time.Parse(time.RFC3339, c.Query("from")); err == nil {
		from = value
	}
	if value, err := time.Parse(time.RFC3339, c.Query("to")); err == nil {
		to = value
	}
	if to.Sub(from) > 7*24*time.Hour {
		from = to.Add(-7 * 24 * time.Hour)
	}
	var total uint64
	err := h.ch.QueryRowContext(c, `SELECT count() FROM click_events WHERE event_time>=? AND event_time<? AND risk_score>=? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR offer_id=toUUIDOrZero(?)) AND (?='' OR has(risk_reasons,?))`, from, to, minRisk, channel, channel, offer, offer, reason, reason).Scan(&total)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	rows, err := h.ch.QueryContext(c, `SELECT event_time,click_id,channel_id,offer_id,link_id,anonymous_subject_id,device_type,browser,risk_score,risk_reasons FROM click_events WHERE event_time>=? AND event_time<? AND risk_score>=? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR offer_id=toUUIDOrZero(?)) AND (?='' OR has(risk_reasons,?)) ORDER BY event_time DESC LIMIT ? OFFSET ?`, from, to, minRisk, channel, channel, offer, offer, reason, reason, size, (page-1)*size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	defer rows.Close()
	items := []gin.H{}
	clickIDs := []uuid.UUID{}
	for rows.Next() {
		var at time.Time
		var clickID, channelID, offerID, linkID uuid.UUID
		var subject, device, browser string
		var score uint8
		var reasons []string
		if rows.Scan(&at, &clickID, &channelID, &offerID, &linkID, &subject, &device, &browser, &score, &reasons) == nil {
			clickIDs = append(clickIDs, clickID)
			items = append(items, gin.H{"occurred_at": at, "click_id": clickID, "channel_id": channelID, "offer_id": offerID, "link_id": linkID, "subject_id": subject, "device": device, "browser": browser, "risk_score": score, "risk_reasons": reasons})
		}
	}
	reviews := map[uuid.UUID]gin.H{}
	if len(clickIDs) > 0 {
		pgRows, queryErr := h.db.Query(c, `SELECT click_id,disposition,note,reviewed_at FROM fx_risk_reviews WHERE click_id=ANY($1)`, clickIDs)
		if queryErr == nil {
			defer pgRows.Close()
			for pgRows.Next() {
				var clickID uuid.UUID
				var disposition, note string
				var reviewedAt time.Time
				if pgRows.Scan(&clickID, &disposition, &note, &reviewedAt) == nil {
					reviews[clickID] = gin.H{"disposition": disposition, "note": note, "reviewed_at": reviewedAt}
				}
			}
		}
	}
	for _, item := range items {
		item["review"] = reviews[item["click_id"].(uuid.UUID)]
	}
	ok(c, gin.H{"items": items, "page": page, "page_size": size, "total": total})
}

func (h *Handler) reviewRiskEvent(c *gin.Context) {
	clickID, err := uuid.Parse(c.Param("click_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ID"})
		return
	}
	var in struct {
		Disposition string `json:"disposition" binding:"required,oneof=observe allow block"`
		Note        string `json:"note" binding:"max=1000"`
	}
	if !bind(c, &in) {
		return
	}
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err = h.db.QueryRow(c, `INSERT INTO fx_risk_reviews(click_id,disposition,note,reviewed_by)VALUES($1,$2,$3,$4)ON CONFLICT(click_id)DO UPDATE SET disposition=EXCLUDED.disposition,note=EXCLUDED.note,reviewed_by=EXCLUDED.reviewed_by,reviewed_at=now(),updated_at=now()RETURNING id`, clickID, in.Disposition, in.Note, u.ID).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "risk_event.review", "risk_event", clickID)
	ok(c, gin.H{"id": id, "click_id": clickID, "disposition": in.Disposition})
}
func (h *Handler) createRisk(c *gin.Context) {
	var in struct {
		ListType    string     `json:"list_type" binding:"required,oneof=black white"`
		SubjectType string     `json:"subject_type" binding:"required,oneof=ip subject channel offer"`
		Value       string     `json:"value" binding:"required,max=512"`
		ScopeType   string     `json:"scope_type" binding:"omitempty,oneof=global channel offer"`
		ScopeID     *uuid.UUID `json:"scope_id"`
		Reason      string     `json:"reason" binding:"max=500"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}
	if !bind(c, &in) {
		return
	}
	if in.ScopeType == "" {
		in.ScopeType = "global"
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(in.Value))))
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err := h.db.QueryRow(c, `INSERT INTO fx_risk_lists(list_type,subject_type,subject_value_hash,scope_type,scope_id,reason,expires_at,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8)RETURNING id`, in.ListType, in.SubjectType, sum[:], in.ScopeType, in.ScopeID, in.Reason, in.ExpiresAt, u.ID).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "risk_list.create", "risk_list", id)
	created(c, gin.H{"id": id, "value_hash_prefix": strings.ToUpper(strings.TrimSpace(in.Value))[:min(4, len(strings.TrimSpace(in.Value)))]})
}
func (h *Handler) listRisk(c *gin.Context) {
	listType, subjectType := c.Query("list_type"), c.Query("subject_type")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_risk_lists WHERE(expires_at IS NULL OR expires_at>now())AND($1='' OR list_type=$1)AND($2='' OR subject_type=$2)`, listType, subjectType).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,list_type,subject_type,encode(subject_value_hash,'hex'),scope_type,scope_id,COALESCE(reason,''),expires_at,created_at FROM fx_risk_lists WHERE(expires_at IS NULL OR expires_at>now())AND($1='' OR list_type=$1)AND($2='' OR subject_type=$2) ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, listType, subjectType, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var lt, st, hash, scope, reason string
		var scopeID *uuid.UUID
		var exp *time.Time
		var created time.Time
		if rows.Scan(&id, &lt, &st, &hash, &scope, &scopeID, &reason, &exp, &created) == nil {
			out = append(out, gin.H{"id": id, "list_type": lt, "subject_type": st, "value_hash": hash[:12], "scope_type": scope, "scope_id": scopeID, "reason": reason, "expires_at": exp, "created_at": created})
		}
	}
	pagedOK(c, out, total)
}
func (h *Handler) deleteRisk(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	tag, err := h.db.Exec(c, `DELETE FROM fx_risk_lists WHERE id=$1`, id)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "risk_list.delete", "risk_list", id)
	c.Status(http.StatusNoContent)
}
