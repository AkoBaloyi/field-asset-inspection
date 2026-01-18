package pagination

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestCursor_EncodeDecode(t *testing.T) {
	original := Cursor{
		Timestamp: time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		ID:        "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
	}

	encoded := original.Encode()
	if encoded == "" {
		t.Error("encoded cursor should not be empty")
	}

	decoded, err := DecodeCursor(encoded)
	if err != nil {
		t.Fatalf("failed to decode cursor: %v", err)
	}

	if !decoded.Timestamp.Equal(original.Timestamp) {
		t.Errorf("timestamp mismatch: expected %v, got %v", original.Timestamp, decoded.Timestamp)
	}

	if decoded.ID != original.ID {
		t.Errorf("ID mismatch: expected %s, got %s", original.ID, decoded.ID)
	}
}

func TestDecodeCursor_Empty(t *testing.T) {
	cursor, err := DecodeCursor("")
	if err != nil {
		t.Errorf("empty string should not error: %v", err)
	}
	if cursor != nil {
		t.Error("empty string should return nil cursor")
	}
}

func TestDecodeCursor_Invalid(t *testing.T) {
	tests := []string{
		"not-base64!@#$",
		"aW52YWxpZA==", // "invalid" in base64
	}

	for _, tc := range tests {
		t.Run(tc, func(t *testing.T) {
			_, err := DecodeCursor(tc)
			if err == nil {
				t.Error("expected error for invalid cursor")
			}
		})
	}
}

func TestParsePageRequest_Defaults(t *testing.T) {
	req := httptest.NewRequest("GET", "/items", nil)

	page, err := ParsePageRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if page.Cursor != nil {
		t.Error("cursor should be nil by default")
	}

	if page.Limit != DefaultLimit {
		t.Errorf("expected default limit %d, got %d", DefaultLimit, page.Limit)
	}
}

func TestParsePageRequest_WithParams(t *testing.T) {
	cursor := Cursor{
		Timestamp: time.Now(),
		ID:        "test-id",
	}
	encoded := cursor.Encode()

	req := httptest.NewRequest("GET", "/items?cursor="+encoded+"&limit=25", nil)

	page, err := ParsePageRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if page.Cursor == nil {
		t.Error("cursor should be parsed")
	}

	if page.Limit != 25 {
		t.Errorf("expected limit 25, got %d", page.Limit)
	}
}

func TestParsePageRequest_LimitBounds(t *testing.T) {
	tests := []struct {
		limit    string
		expected int
	}{
		{"0", 1},
		{"-5", 1},
		{"200", MaxLimit},
		{"50", 50},
	}

	for _, tc := range tests {
		t.Run(tc.limit, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/items?limit="+tc.limit, nil)
			page, _ := ParsePageRequest(req)

			if page.Limit != tc.expected {
				t.Errorf("expected limit %d, got %d", tc.expected, page.Limit)
			}
		})
	}
}

func TestBuildPageResponse_NoMore(t *testing.T) {
	type Item struct {
		ID        string
		CreatedAt time.Time
	}

	items := []Item{
		{ID: "1", CreatedAt: time.Now()},
		{ID: "2", CreatedAt: time.Now()},
	}

	result, pagination := BuildPageResponse(items, 10, func(i Item) Cursor {
		return Cursor{Timestamp: i.CreatedAt, ID: i.ID}
	})

	if len(result) != 2 {
		t.Errorf("expected 2 items, got %d", len(result))
	}

	if pagination.HasMore {
		t.Error("should not have more")
	}

	if pagination.NextCursor != nil {
		t.Error("next cursor should be nil")
	}
}

func TestBuildPageResponse_HasMore(t *testing.T) {
	type Item struct {
		ID        string
		CreatedAt time.Time
	}

	// 11 items with limit 10 = has more
	items := make([]Item, 11)
	for i := range items {
		items[i] = Item{ID: string(rune('a' + i)), CreatedAt: time.Now()}
	}

	result, pagination := BuildPageResponse(items, 10, func(i Item) Cursor {
		return Cursor{Timestamp: i.CreatedAt, ID: i.ID}
	})

	if len(result) != 10 {
		t.Errorf("expected 10 items, got %d", len(result))
	}

	if !pagination.HasMore {
		t.Error("should have more")
	}

	if pagination.NextCursor == nil {
		t.Error("next cursor should be set")
	}
}

func TestCursorCondition(t *testing.T) {
	cursor := &Cursor{
		Timestamp: time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		ID:        "test-id",
	}

	condition, args := CursorCondition(cursor, "created_at", "id", 1)

	if condition == "" {
		t.Error("condition should not be empty")
	}

	if len(args) != 2 {
		t.Errorf("expected 2 args, got %d", len(args))
	}

	// Nil cursor should return empty
	condition, args = CursorCondition(nil, "created_at", "id", 1)
	if condition != "" {
		t.Error("nil cursor should return empty condition")
	}
	if args != nil {
		t.Error("nil cursor should return nil args")
	}
}

func TestOrderByClause(t *testing.T) {
	clause := OrderByClause("created_at", "id")

	expected := " ORDER BY created_at DESC, id DESC"
	if clause != expected {
		t.Errorf("expected %q, got %q", expected, clause)
	}
}

func TestNewPaginatedResponse(t *testing.T) {
	type Item struct {
		ID        string
		CreatedAt time.Time
	}

	items := []Item{
		{ID: "1", CreatedAt: time.Now()},
		{ID: "2", CreatedAt: time.Now()},
		{ID: "3", CreatedAt: time.Now()}, // Extra item
	}

	resp := NewPaginatedResponse(items, 2, func(i Item) Cursor {
		return Cursor{Timestamp: i.CreatedAt, ID: i.ID}
	})

	if len(resp.Data) != 2 {
		t.Errorf("expected 2 items, got %d", len(resp.Data))
	}

	if !resp.Pagination.HasMore {
		t.Error("should have more")
	}
}
