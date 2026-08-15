package events

import "time"

const SchemaVersion = 1

type TrafficDecision struct {
	SchemaVersion     int       `json:"schema_version"`
	EventID           string    `json:"event_id"`
	EventType         string    `json:"event_type"`
	OccurredAt        time.Time `json:"occurred_at"`
	ReceivedAt        time.Time `json:"received_at"`
	RequestID         string    `json:"request_id"`
	ClickID           string    `json:"click_id"`
	LinkID            string    `json:"link_id"`
	ChannelID         string    `json:"channel_id"`
	OfferID           string    `json:"offer_id"`
	DestinationID     string    `json:"destination_id"`
	SubjectID         string    `json:"anonymous_subject_id"`
	SessionID         string    `json:"session_id"`
	IPHash            string    `json:"ip_hash"`
	Country           string    `json:"country"`
	Device            string    `json:"device_type"`
	OS                string    `json:"os"`
	Browser           string    `json:"browser"`
	RefererDomain     string    `json:"referer_domain"`
	SubIDs            [5]string `json:"sub_ids"`
	RiskScore         uint8     `json:"risk_score"`
	RiskReasons       []string  `json:"risk_reasons"`
	Revenue           string    `json:"revenue"`
	Cost              string    `json:"cost"`
	AttributionPayout string    `json:"attribution_payout,omitempty"`
	ConfigVersion     int       `json:"config_version"`
	RedirectStatus    int       `json:"redirect_status"`
	LatencyMS         int64     `json:"latency_ms"`
	Candidates        []string  `json:"candidates"`
	Excluded          []string  `json:"excluded"`
	Selector          string    `json:"selector"`
	RuleSetID         string    `json:"rule_set_id,omitempty"`
	FallbackReason    string    `json:"fallback_reason,omitempty"`
	TrafficbackDepth  uint8     `json:"trafficback_depth,omitempty"`
}
type Conversion struct {
	SchemaVersion int       `json:"schema_version"`
	EventID       string    `json:"event_id"`
	EventType     string    `json:"event_type"`
	OccurredAt    time.Time `json:"occurred_at"`
	ConversionID  string    `json:"conversion_id"`
	ClickID       string    `json:"click_id"`
	AdvertiserID  string    `json:"advertiser_id"`
	ChannelID     string    `json:"channel_id"`
	OfferID       string    `json:"offer_id"`
	Amount        string    `json:"amount"`
	Payout        string    `json:"payout"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
}
type Postback struct {
	SchemaVersion int       `json:"schema_version"`
	EventID       string    `json:"event_id"`
	OccurredAt    time.Time `json:"occurred_at"`
	DeliveryID    string    `json:"delivery_id"`
	ConversionID  string    `json:"conversion_id"`
	ChannelID     string    `json:"channel_id"`
	Status        string    `json:"status"`
	Attempt       uint8     `json:"attempt"`
	HTTPStatus    uint16    `json:"http_status"`
	LatencyMS     uint32    `json:"latency_ms"`
	ErrorClass    string    `json:"error_class"`
}
