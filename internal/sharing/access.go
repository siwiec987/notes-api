package sharing

import (
	"encoding/json"
	"errors"
	"fmt"
)

type AccessLevel uint8

const (
	AccessNone AccessLevel = 0
	AccessRead AccessLevel = 1
	AccessEdit AccessLevel = 2
)

func ParseAccessLevel(s string) (AccessLevel, error) {
	switch s {
	case "read":
		return AccessRead, nil
	case "edit":
		return AccessEdit, nil
	default:
		return AccessNone, fmt.Errorf("invalid access level %q: must be \"read\" or \"edit\"", s)
	}
}

func (a AccessLevel) String() string {
	switch a {
	case AccessRead:
		return "read"
	case AccessEdit:
		return "edit"
	default:
		return "none"
	}
}

func (a AccessLevel) MarshalJSON() ([]byte, error) {
	if a != AccessRead && a != AccessEdit {
		return nil, fmt.Errorf("cannot marshal access level %d", uint8(a))
	}
	return json.Marshal(a.String())
}

func (a *AccessLevel) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil || string(data) == "null" {
		return errors.New(`access must be "read" or "edit"`)
	}
	level, err := ParseAccessLevel(s)
	if err != nil {
		return err
	}
	*a = level
	return nil
}
