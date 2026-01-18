// Package attestation provides formal attestation management for critical workflow actions.
// Attestations are immutable records that capture accountability for actions like
// triage, assign, submit, approve, reject, and close operations.
package attestation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ActionType represents the type of workflow action being attested.
type ActionType string

const (
	ActionTriage  ActionType = "TRIAGE"
	ActionAssign  ActionType = "ASSIGN"
	ActionSubmit  ActionType = "SUBMIT"
	ActionApprove ActionType = "APPROVE"
	ActionReject  ActionType = "REJECT"
	ActionClose   ActionType = "CLOSE"
)

// ValidActionTypes returns all valid action types.
func ValidActionTypes() []ActionType {
	return []ActionType{
		ActionTriage,
		ActionAssign,
		ActionSubmit,
		ActionApprove,
		ActionReject,
		ActionClose,
	}
}

// IsValid checks if the action type is valid.
func (a ActionType) IsValid() bool {
	for _, valid := range ValidActionTypes() {
		if a == valid {
			return true
		}
	}
	return false
}

// ResourceType represents the type of resource being attested.
type ResourceType string

const (
	ResourceTicket     ResourceType = "ticket"
	ResourceInspection ResourceType = "inspection"
	ResourceReview     ResourceType = "review"
	ResourceWorkOrder  ResourceType = "work_order"
)

// ValidResourceTypes returns all valid resource types.
func ValidResourceTypes() []ResourceType {
	return []ResourceType{
		ResourceTicket,
		ResourceInspection,
		ResourceReview,
		ResourceWorkOrder,
	}
}

// IsValid checks if the resource type is valid.
func (r ResourceType) IsValid() bool {
	for _, valid := range ValidResourceTypes() {
		if r == valid {
			return true
		}
	}
	return false
}

// Attestation represents a formal, immutable declaration by an actor
// confirming an action reflects the true state to the best of their
// professional knowledge.
type Attestation struct {
	ID           uuid.UUID    `json:"id"`
	ActionType   ActionType   `json:"action_type"`
	ActorID      uuid.UUID    `json:"actor_id"`
	ActorName    string       `json:"actor_name"`
	ActorRole    string       `json:"actor_role"`
	Declaration  string       `json:"declaration"`
	ResourceType ResourceType `json:"resource_type"`
	ResourceID   uuid.UUID    `json:"resource_id"`
	Timestamp    time.Time    `json:"timestamp"`
	IPAddress    string       `json:"ip_address,omitempty"`
	DeviceID     string       `json:"device_id,omitempty"`
	DataHash     string       `json:"data_hash"` // SHA-256 of the external data being attested
	ContentHash  string       `json:"content_hash"`
}

// hashableContent represents the content used for hash calculation.
// This excludes ID and ContentHash as they are derived values.
type hashableContent struct {
	ActionType   ActionType   `json:"action_type"`
	ActorID      uuid.UUID    `json:"actor_id"`
	ActorName    string       `json:"actor_name"`
	ActorRole    string       `json:"actor_role"`
	Declaration  string       `json:"declaration"`
	ResourceType ResourceType `json:"resource_type"`
	ResourceID   uuid.UUID    `json:"resource_id"`
	Timestamp    time.Time    `json:"timestamp"`
	IPAddress    string       `json:"ip_address,omitempty"`
	DeviceID     string       `json:"device_id,omitempty"`
	DataHash     string       `json:"data_hash"`
}

// CalculateContentHash computes the SHA-256 hash of the attestation content.
// This is used for integrity verification.
func (a *Attestation) CalculateContentHash() (string, error) {
	content := hashableContent{
		ActionType:   a.ActionType,
		ActorID:      a.ActorID,
		ActorName:    a.ActorName,
		ActorRole:    a.ActorRole,
		Declaration:  a.Declaration,
		ResourceType: a.ResourceType,
		ResourceID:   a.ResourceID,
		Timestamp:    a.Timestamp,
		IPAddress:    a.IPAddress,
		DeviceID:     a.DeviceID,
		DataHash:     a.DataHash,
	}

	jsonBytes, err := json.Marshal(content)
	if err != nil {
		return "", fmt.Errorf("failed to marshal attestation content: %w", err)
	}

	hash := sha256.Sum256(jsonBytes)
	return hex.EncodeToString(hash[:]), nil
}

// Verify checks if the attestation's content hash matches the calculated hash.
func (a *Attestation) Verify() (bool, error) {
	calculatedHash, err := a.CalculateContentHash()
	if err != nil {
		return false, err
	}
	return a.ContentHash == calculatedHash, nil
}

// ToJSON serializes the attestation to JSON.
func (a *Attestation) ToJSON() ([]byte, error) {
	return json.Marshal(a)
}

// FromJSON deserializes an attestation from JSON.
func FromJSON(data []byte) (*Attestation, error) {
	var a Attestation
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("failed to unmarshal attestation: %w", err)
	}
	return &a, nil
}

// Equal checks if two attestations are equivalent.
func (a *Attestation) Equal(other *Attestation) bool {
	if a == nil || other == nil {
		return a == other
	}
	return a.ID == other.ID &&
		a.ActionType == other.ActionType &&
		a.ActorID == other.ActorID &&
		a.ActorName == other.ActorName &&
		a.ActorRole == other.ActorRole &&
		a.Declaration == other.Declaration &&
		a.ResourceType == other.ResourceType &&
		a.ResourceID == other.ResourceID &&
		a.Timestamp.Equal(other.Timestamp) &&
		a.IPAddress == other.IPAddress &&
		a.DeviceID == other.DeviceID &&
		a.DataHash == other.DataHash &&
		a.ContentHash == other.ContentHash
}

// CreateAttestationRequest represents a request to create a new attestation.
type CreateAttestationRequest struct {
	ActionType   ActionType   `json:"action_type"`
	ActorID      uuid.UUID    `json:"actor_id"`
	ActorName    string       `json:"actor_name"`
	ActorRole    string       `json:"actor_role"`
	Declaration  string       `json:"declaration"`
	ResourceType ResourceType `json:"resource_type"`
	ResourceID   uuid.UUID    `json:"resource_id"`
	IPAddress    string       `json:"ip_address,omitempty"`
	DeviceID     string       `json:"device_id,omitempty"`
	DataHash     string       `json:"data_hash"` // Required: hash of the data being signed
}

// Validate checks if the create request is valid.
func (r *CreateAttestationRequest) Validate() error {
	if !r.ActionType.IsValid() {
		return fmt.Errorf("invalid action type: %s", r.ActionType)
	}
	if r.ActorID == uuid.Nil {
		return fmt.Errorf("actor_id is required")
	}
	if r.ActorName == "" {
		return fmt.Errorf("actor_name is required")
	}
	if r.ActorRole == "" {
		return fmt.Errorf("actor_role is required")
	}
	if r.Declaration == "" {
		return fmt.Errorf("declaration is required")
	}
	if !r.ResourceType.IsValid() {
		return fmt.Errorf("invalid resource type: %s", r.ResourceType)
	}
	if r.ResourceID == uuid.Nil {
		return fmt.Errorf("resource_id is required")
	}
	if r.DataHash == "" {
		return fmt.Errorf("data_hash is required")
	}
	return nil
}

// NewAttestation creates a new attestation from a create request.
func NewAttestation(req CreateAttestationRequest) (*Attestation, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	a := &Attestation{
		ID:           uuid.New(),
		ActionType:   req.ActionType,
		ActorID:      req.ActorID,
		ActorName:    req.ActorName,
		ActorRole:    req.ActorRole,
		Declaration:  req.Declaration,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceID,
		Timestamp:    time.Now().UTC(),
		IPAddress:    req.IPAddress,
		DeviceID:     req.DeviceID,
		DataHash:     req.DataHash,
	}

	hash, err := a.CalculateContentHash()
	if err != nil {
		return nil, fmt.Errorf("failed to calculate content hash: %w", err)
	}
	a.ContentHash = hash

	return a, nil
}
