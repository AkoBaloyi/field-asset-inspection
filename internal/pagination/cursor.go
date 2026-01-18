package pagination

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// ============================================================================
// CURSOR-BASED PAGINATION
// Stable, consistent pagination using (timestamp, id) cursors
// ============================================================================

// Cursor represents a pagination cursor
type Cursor struct {
	Timestamp time.Time `json:"t"`
	ID        string    `json:"i"`
}

// Encode encodes the cursor to a URL-safe string
func (c Cursor) Encode() string {
	data, _ := json.Marshal(c)
	return base64.URLEncoding.EncodeToString(data)
}

// DecodeCursor decodes a cursor string
func DecodeCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}

	data, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor encoding")
	}

	var c Cursor
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("invalid cursor format")
	}

	return &c, nil
}

// PageRequest represents pagination parameters from a request
type PageRequest struct {
	Cursor *Cursor
	Limit  int
}

// PageResponse represents pagination metadata in a response
type PageResponse struct {
	NextCursor *string `json:"next_cursor,omitempty"`
	PrevCursor *string `json:"prev_cursor,omitempty"`
	HasMore    bool    `json:"has_more"`
	Limit      int     `json:"limit"`
}

// DefaultLimit is the default page size
const DefaultLimit = 50

// MaxLimit is the maximum allowed page size
const MaxLimit = 100

// ParsePageRequest extracts pagination parameters from an HTTP request
func ParsePageRequest(r *http.Request) (*PageRequest, error) {
	query := r.URL.Query()

	// Parse cursor
	cursorStr := query.Get("cursor")
	cursor, err := DecodeCursor(cursorStr)
	if err != nil {
		return nil, err
	}

	// Parse limit
	limit := DefaultLimit
	if limitStr := query.Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil {
			limit = l
		}
	}

	// Enforce limits
	if limit < 1 {
		limit = 1
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	return &PageRequest{
		Cursor: cursor,
		Limit:  limit,
	}, nil
}

// BuildPageResponse creates pagination metadata from results
// items should have one extra item to detect if there are more results
func BuildPageResponse[T any](items []T, limit int, getCursor func(T) Cursor) ([]T, PageResponse) {
	hasMore := len(items) > limit
	
	// Trim to actual limit
	if hasMore {
		items = items[:limit]
	}

	resp := PageResponse{
		HasMore: hasMore,
		Limit:   limit,
	}

	// Set next cursor if there are more results
	if hasMore && len(items) > 0 {
		lastItem := items[len(items)-1]
		cursor := getCursor(lastItem)
		encoded := cursor.Encode()
		resp.NextCursor = &encoded
	}

	return items, resp
}

// ============================================================================
// SQL HELPERS
// ============================================================================

// CursorCondition returns SQL condition for cursor-based pagination
// Returns (condition, args) to be appended to WHERE clause
// 
// Usage:
//   condition, args := pagination.CursorCondition(cursor, "created_at", "id", 1)
//   query += condition
//   allArgs = append(allArgs, args...)
func CursorCondition(cursor *Cursor, timestampCol, idCol string, startArgIdx int) (string, []interface{}) {
	if cursor == nil {
		return "", nil
	}

	// Use tuple comparison for stable ordering
	// (timestamp, id) < (cursor_timestamp, cursor_id)
	condition := fmt.Sprintf(
		" AND (%s, %s) < ($%d, $%d)",
		timestampCol, idCol, startArgIdx, startArgIdx+1,
	)

	return condition, []interface{}{cursor.Timestamp, cursor.ID}
}

// OrderByClause returns the ORDER BY clause for cursor pagination
// Always orders by (timestamp DESC, id DESC) for consistency
func OrderByClause(timestampCol, idCol string) string {
	return fmt.Sprintf(" ORDER BY %s DESC, %s DESC", timestampCol, idCol)
}

// ============================================================================
// RESPONSE WRAPPER
// ============================================================================

// PaginatedResponse wraps any list response with pagination metadata
type PaginatedResponse[T any] struct {
	Data       []T          `json:"data"`
	Pagination PageResponse `json:"pagination"`
}

// NewPaginatedResponse creates a paginated response
func NewPaginatedResponse[T any](items []T, limit int, getCursor func(T) Cursor) PaginatedResponse[T] {
	trimmed, pagination := BuildPageResponse(items, limit, getCursor)
	return PaginatedResponse[T]{
		Data:       trimmed,
		Pagination: pagination,
	}
}
