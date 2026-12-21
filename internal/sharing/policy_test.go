package sharing

import (
	"encoding/json"
	"testing"
)

func TestAccessLevelJSON(t *testing.T) {
	t.Run("marshals to API strings", func(t *testing.T) {
		tests := []struct {
			level    AccessLevel
			expected string
		}{
			{AccessRead, `"read"`},
			{AccessEdit, `"edit"`},
		}
		for _, tt := range tests {
			t.Run(tt.expected, func(t *testing.T) {
				got, err := json.Marshal(tt.level)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if string(got) != tt.expected {
					t.Errorf("expected %s, got %s", tt.expected, got)
				}
			})
		}
	})

	t.Run("marshalling AccessNone fails", func(t *testing.T) {
		if _, err := json.Marshal(AccessNone); err == nil {
			t.Error("expected error when marshalling AccessNone")
		}
	})

	t.Run("unmarshals inside a request body", func(t *testing.T) {
		tests := []struct {
			body     string
			expected AccessLevel
		}{
			{`{"access":"read"}`, AccessRead},
			{`{"access":"edit"}`, AccessEdit},
		}
		for _, tt := range tests {
			t.Run(tt.body, func(t *testing.T) {
				var body struct {
					Access AccessLevel `json:"access"`
				}
				if err := json.Unmarshal([]byte(tt.body), &body); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if body.Access != tt.expected {
					t.Errorf("expected %v, got %v", tt.expected, body.Access)
				}
			})
		}
	})

	t.Run("rejects invalid values", func(t *testing.T) {
		inputs := []string{`"admin"`, `""`, `2`, `null`, `true`}
		for _, input := range inputs {
			t.Run(input, func(t *testing.T) {
				var level AccessLevel
				if err := json.Unmarshal([]byte(input), &level); err == nil {
					t.Errorf("expected error for %s, got level %v", input, level)
				}
			})
		}
	})
}

func TestDecide(t *testing.T) {
	owner := OwnerRelation()
	editor := RecipientRelation(AccessEdit)
	reader := RecipientRelation(AccessRead)
	none := NoRelation()

	tests := []struct {
		name     string
		relation Relation
		action   Action
		expected Decision
	}{
		{"owner views in shared with me", owner, ActionView, NotFound},
		{"editor views in shared with me", editor, ActionView, Allowed},
		{"reader views in shared with me", reader, ActionView, Allowed},
		{"stranger views in shared with me", none, ActionView, NotFound},

		{"owner edits through recipient endpoint", owner, ActionEditContent, NotFound},
		{"editor edits content", editor, ActionEditContent, Allowed},
		{"reader edits content", reader, ActionEditContent, Forbidden},
		{"stranger edits content", none, ActionEditContent, NotFound},

		{"owner manages shares", owner, ActionManageShares, Allowed},
		{"editor manages shares", editor, ActionManageShares, Forbidden},
		{"reader manages shares", reader, ActionManageShares, Forbidden},
		{"stranger manages shares", none, ActionManageShares, NotFound},

		{"owner leaves", owner, ActionLeave, NotFound},
		{"editor leaves", editor, ActionLeave, Allowed},
		{"reader leaves", reader, ActionLeave, Allowed},
		{"stranger leaves", none, ActionLeave, NotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide(tt.relation, tt.action)
			if got != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}

func TestRecipientRelationWithoutAccessIsNoRelation(t *testing.T) {
	if got := Decide(RecipientRelation(AccessNone), ActionView); got != NotFound {
		t.Errorf("expected NotFound, got %v", got)
	}
}

func TestAccessLevelOrdering(t *testing.T) {
	if !(AccessEdit > AccessRead && AccessRead > AccessNone) {
		t.Error("expected edit > read > none")
	}
}

func TestParseAccessLevel(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    AccessLevel
		expectError bool
	}{
		{name: "read", input: "read", expected: AccessRead},
		{name: "edit", input: "edit", expected: AccessEdit},
		{name: "empty string is rejected", input: "", expectError: true},
		{name: "unknown value is rejected", input: "admin", expectError: true},
		{name: "case-sensitive", input: "READ", expectError: true},
		{name: "numeric value is rejected", input: "1", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAccessLevel(tt.input)
			if tt.expectError {
				if err == nil {
					t.Errorf("expected error for %q, got level %v", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}
