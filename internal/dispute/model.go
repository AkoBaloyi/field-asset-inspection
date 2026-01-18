// Package dispute provides dispute management for inspection disagreements.
// Disputes allow Engineers to formally challenge inspection findings with
// structured categories and reasoning, while preserving the complete history
// of rebuttals and resolutions.
package dispute

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// DisputeCategory represents the type of dispute being raised.
type DisputeCategory string

const (
	CategoryInsufficientEvidence    DisputeCategory = "INSUFFICIENT_EVIDENCE"
	CategoryInconsistentMeasurements DisputeCategory = "INCONSISTENT_MEASUREMENTS"
	CategoryUnrealisticTiming       DisputeCategory = "UNREALISTIC_TIMING"
)

// ValidDisputeCategories returns all valid dispute categories.
func ValidDisputeCategories() []DisputeCategory {
	return []DisputeCategory{
		CategoryInsufficientEvidence,
		CategoryInconsistentMeasurements,
		CategoryUnrealisticTiming,
	}
}

// IsValid checks if the dispute category is valid.
func (c DisputeCategory) IsValid() bool {
	for _, valid := range ValidDisputeCategories() {
		if c == valid {
			return true
		}
	}
	return false
}

// DisputeStatus represents the current state of a dispute.
type DisputeStatus string

const (
	StatusOpen      DisputeStatus = "OPEN"
	StatusRebutted  DisputeStatus = "REBUTTED"
	StatusResolved  DisputeStatus = "RESOLVED"
	StatusEscalated DisputeStatus = "ESCALATED"
)

// ValidDisputeStatuses returns all valid dispute statuses.
func ValidDisputeStatuses() []DisputeStatus {
	return []DisputeStatus{
		StatusOpen,
		StatusRebutted,
		StatusResolved,
		StatusEscalated,
	}
}

// IsValid checks if the dispute status is valid.
func (s DisputeStatus) IsValid() bool {
	for _, valid := range ValidDisputeStatuses() {
		if s == valid {
			return true
		}
	}
	return false
}

// ResolutionType represents the type of resolution for a dispute.
type ResolutionType string

const (
	ResolutionOverride              ResolutionType = "OVERRIDE"
	ResolutionEscalate              ResolutionType = "ESCALATE"
	ResolutionApproveWithReservations ResolutionType = "APPROVE_WITH_RESERVATIONS"
)

// ValidResolutionTypes returns all valid resolution types.
func ValidResolutionTypes() []ResolutionType {
	return []ResolutionType{
		ResolutionOverride,
		ResolutionEscalate,
		ResolutionApproveWithReservations,
	}
}

// IsValid checks if the resolution type is valid.
func (r ResolutionType) IsValid() bool {
	for _, valid := range ValidResolutionTypes() {
		if r == valid {
			return true
		}
	}
	return false
}


// Dispute represents a structured disagreement raised by an Engineer
// against inspection findings.
type Dispute struct {
	ID           uuid.UUID       `json:"id"`
	InspectionID uuid.UUID       `json:"inspection_id"`
	RaisedBy     uuid.UUID       `json:"raised_by"`
	Category     DisputeCategory `json:"category"`
	Reasoning    string          `json:"reasoning"`
	Status       DisputeStatus   `json:"status"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Rebuttals    []Rebuttal      `json:"rebuttals,omitempty"`
	Resolution   *Resolution     `json:"resolution,omitempty"`
}

// Rebuttal represents a Technician's response to a dispute.
type Rebuttal struct {
	ID                 uuid.UUID `json:"id"`
	DisputeID          uuid.UUID `json:"dispute_id"`
	TechnicianID       uuid.UUID `json:"technician_id"`
	RebuttalText       string    `json:"rebuttal_text"`
	AdditionalEvidence []string  `json:"additional_evidence"`
	CreatedAt          time.Time `json:"created_at"`
}

// Resolution represents the final resolution of a dispute.
type Resolution struct {
	ID            uuid.UUID      `json:"id"`
	DisputeID     uuid.UUID      `json:"dispute_id"`
	ResolvedBy    uuid.UUID      `json:"resolved_by"`
	Type          ResolutionType `json:"type"`
	Justification string         `json:"justification"`
	CreatedAt     time.Time      `json:"created_at"`
}

// DisputeHistory represents the complete history of a dispute including
// all rebuttals and resolution in chronological order.
type DisputeHistory struct {
	Dispute    *Dispute     `json:"dispute"`
	Rebuttals  []Rebuttal   `json:"rebuttals"`
	Resolution *Resolution  `json:"resolution,omitempty"`
	Events     []HistoryEvent `json:"events"`
}

// HistoryEvent represents a single event in the dispute history timeline.
type HistoryEvent struct {
	Type      string    `json:"type"` // "DISPUTE_CREATED", "REBUTTAL_ADDED", "RESOLVED"
	Timestamp time.Time `json:"timestamp"`
	ActorID   uuid.UUID `json:"actor_id"`
	Details   string    `json:"details"`
}

// ToJSON serializes the dispute to JSON.
func (d *Dispute) ToJSON() ([]byte, error) {
	return json.Marshal(d)
}

// FromJSON deserializes a dispute from JSON.
func FromJSON(data []byte) (*Dispute, error) {
	var d Dispute
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("failed to unmarshal dispute: %w", err)
	}
	return &d, nil
}

// Equal checks if two disputes are equivalent (excluding rebuttals and resolution).
func (d *Dispute) Equal(other *Dispute) bool {
	if d == nil || other == nil {
		return d == other
	}
	return d.ID == other.ID &&
		d.InspectionID == other.InspectionID &&
		d.RaisedBy == other.RaisedBy &&
		d.Category == other.Category &&
		d.Reasoning == other.Reasoning &&
		d.Status == other.Status &&
		d.CreatedAt.Equal(other.CreatedAt) &&
		d.UpdatedAt.Equal(other.UpdatedAt)
}

// RebuttalToJSON serializes a rebuttal to JSON.
func (r *Rebuttal) ToJSON() ([]byte, error) {
	return json.Marshal(r)
}

// RebuttalFromJSON deserializes a rebuttal from JSON.
func RebuttalFromJSON(data []byte) (*Rebuttal, error) {
	var r Rebuttal
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("failed to unmarshal rebuttal: %w", err)
	}
	return &r, nil
}

// Equal checks if two rebuttals are equivalent.
func (r *Rebuttal) Equal(other *Rebuttal) bool {
	if r == nil || other == nil {
		return r == other
	}
	if r.ID != other.ID ||
		r.DisputeID != other.DisputeID ||
		r.TechnicianID != other.TechnicianID ||
		r.RebuttalText != other.RebuttalText ||
		!r.CreatedAt.Equal(other.CreatedAt) {
		return false
	}
	// Compare additional evidence
	if len(r.AdditionalEvidence) != len(other.AdditionalEvidence) {
		return false
	}
	for i, ev := range r.AdditionalEvidence {
		if ev != other.AdditionalEvidence[i] {
			return false
		}
	}
	return true
}

// ResolutionToJSON serializes a resolution to JSON.
func (res *Resolution) ToJSON() ([]byte, error) {
	return json.Marshal(res)
}

// ResolutionFromJSON deserializes a resolution from JSON.
func ResolutionFromJSON(data []byte) (*Resolution, error) {
	var res Resolution
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("failed to unmarshal resolution: %w", err)
	}
	return &res, nil
}

// Equal checks if two resolutions are equivalent.
func (res *Resolution) Equal(other *Resolution) bool {
	if res == nil || other == nil {
		return res == other
	}
	return res.ID == other.ID &&
		res.DisputeID == other.DisputeID &&
		res.ResolvedBy == other.ResolvedBy &&
		res.Type == other.Type &&
		res.Justification == other.Justification &&
		res.CreatedAt.Equal(other.CreatedAt)
}


// CreateDisputeRequest represents a request to create a new dispute.
type CreateDisputeRequest struct {
	InspectionID uuid.UUID       `json:"inspection_id"`
	RaisedBy     uuid.UUID       `json:"raised_by"`
	Category     DisputeCategory `json:"category"`
	Reasoning    string          `json:"reasoning"`
}

// Validate checks if the create dispute request is valid.
func (r *CreateDisputeRequest) Validate() error {
	if r.InspectionID == uuid.Nil {
		return fmt.Errorf("inspection_id is required")
	}
	if r.RaisedBy == uuid.Nil {
		return fmt.Errorf("raised_by is required")
	}
	if !r.Category.IsValid() {
		return fmt.Errorf("invalid category: %s", r.Category)
	}
	if r.Reasoning == "" {
		return fmt.Errorf("reasoning is required")
	}
	return nil
}

// NewDispute creates a new dispute from a create request.
func NewDispute(req CreateDisputeRequest) (*Dispute, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	return &Dispute{
		ID:           uuid.New(),
		InspectionID: req.InspectionID,
		RaisedBy:     req.RaisedBy,
		Category:     req.Category,
		Reasoning:    req.Reasoning,
		Status:       StatusOpen,
		CreatedAt:    now,
		UpdatedAt:    now,
		Rebuttals:    []Rebuttal{},
	}, nil
}

// CreateRebuttalRequest represents a request to create a new rebuttal.
type CreateRebuttalRequest struct {
	DisputeID          uuid.UUID `json:"dispute_id"`
	TechnicianID       uuid.UUID `json:"technician_id"`
	RebuttalText       string    `json:"rebuttal_text"`
	AdditionalEvidence []string  `json:"additional_evidence"`
}

// Validate checks if the create rebuttal request is valid.
func (r *CreateRebuttalRequest) Validate() error {
	if r.DisputeID == uuid.Nil {
		return fmt.Errorf("dispute_id is required")
	}
	if r.TechnicianID == uuid.Nil {
		return fmt.Errorf("technician_id is required")
	}
	if r.RebuttalText == "" {
		return fmt.Errorf("rebuttal_text is required")
	}
	return nil
}

// NewRebuttal creates a new rebuttal from a create request.
func NewRebuttal(req CreateRebuttalRequest) (*Rebuttal, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	evidence := req.AdditionalEvidence
	if evidence == nil {
		evidence = []string{}
	}

	return &Rebuttal{
		ID:                 uuid.New(),
		DisputeID:          req.DisputeID,
		TechnicianID:       req.TechnicianID,
		RebuttalText:       req.RebuttalText,
		AdditionalEvidence: evidence,
		CreatedAt:          time.Now().UTC(),
	}, nil
}

// CreateResolutionRequest represents a request to create a new resolution.
type CreateResolutionRequest struct {
	DisputeID     uuid.UUID      `json:"dispute_id"`
	ResolvedBy    uuid.UUID      `json:"resolved_by"`
	Type          ResolutionType `json:"type"`
	Justification string         `json:"justification"`
}

// Validate checks if the create resolution request is valid.
func (r *CreateResolutionRequest) Validate() error {
	if r.DisputeID == uuid.Nil {
		return fmt.Errorf("dispute_id is required")
	}
	if r.ResolvedBy == uuid.Nil {
		return fmt.Errorf("resolved_by is required")
	}
	if !r.Type.IsValid() {
		return fmt.Errorf("invalid resolution type: %s", r.Type)
	}
	if r.Justification == "" {
		return fmt.Errorf("justification is required")
	}
	return nil
}

// NewResolution creates a new resolution from a create request.
func NewResolution(req CreateResolutionRequest) (*Resolution, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	return &Resolution{
		ID:            uuid.New(),
		DisputeID:     req.DisputeID,
		ResolvedBy:    req.ResolvedBy,
		Type:          req.Type,
		Justification: req.Justification,
		CreatedAt:     time.Now().UTC(),
	}, nil
}

// GetHistory builds the complete dispute history with all events in chronological order.
func (d *Dispute) GetHistory() *DisputeHistory {
	history := &DisputeHistory{
		Dispute:    d,
		Rebuttals:  d.Rebuttals,
		Resolution: d.Resolution,
		Events:     []HistoryEvent{},
	}

	// Add dispute creation event
	history.Events = append(history.Events, HistoryEvent{
		Type:      "DISPUTE_CREATED",
		Timestamp: d.CreatedAt,
		ActorID:   d.RaisedBy,
		Details:   fmt.Sprintf("Dispute raised with category: %s", d.Category),
	})

	// Add rebuttal events
	for _, rebuttal := range d.Rebuttals {
		history.Events = append(history.Events, HistoryEvent{
			Type:      "REBUTTAL_ADDED",
			Timestamp: rebuttal.CreatedAt,
			ActorID:   rebuttal.TechnicianID,
			Details:   fmt.Sprintf("Rebuttal submitted with %d additional evidence items", len(rebuttal.AdditionalEvidence)),
		})
	}

	// Add resolution event if exists
	if d.Resolution != nil {
		history.Events = append(history.Events, HistoryEvent{
			Type:      "RESOLVED",
			Timestamp: d.Resolution.CreatedAt,
			ActorID:   d.Resolution.ResolvedBy,
			Details:   fmt.Sprintf("Dispute resolved with type: %s", d.Resolution.Type),
		})
	}

	return history
}

// AddRebuttal adds a rebuttal to the dispute and updates the status.
func (d *Dispute) AddRebuttal(rebuttal *Rebuttal) error {
	if rebuttal.DisputeID != d.ID {
		return fmt.Errorf("rebuttal dispute_id does not match dispute id")
	}
	d.Rebuttals = append(d.Rebuttals, *rebuttal)
	if d.Status == StatusOpen {
		d.Status = StatusRebutted
	}
	d.UpdatedAt = time.Now().UTC()
	return nil
}

// Resolve resolves the dispute with the given resolution.
func (d *Dispute) Resolve(resolution *Resolution) error {
	if resolution.DisputeID != d.ID {
		return fmt.Errorf("resolution dispute_id does not match dispute id")
	}
	if d.Resolution != nil {
		return fmt.Errorf("dispute already has a resolution")
	}
	d.Resolution = resolution
	if resolution.Type == ResolutionEscalate {
		d.Status = StatusEscalated
	} else {
		d.Status = StatusResolved
	}
	d.UpdatedAt = time.Now().UTC()
	return nil
}
