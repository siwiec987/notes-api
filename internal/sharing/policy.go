package sharing

import "fmt"

type Relation struct {
	owner  bool
	access AccessLevel
}

func OwnerRelation() Relation { return Relation{owner: true} }

func RecipientRelation(level AccessLevel) Relation { return Relation{access: level} }

func NoRelation() Relation { return Relation{} }

type Action int

const (
	ActionView Action = iota
	ActionEditContent
	ActionManageShares
	ActionLeave
)

type Decision int

const (
	Allowed Decision = iota
	Forbidden
	NotFound
)

func (d Decision) String() string {
	switch d {
	case Allowed:
		return "Allowed"
	case Forbidden:
		return "Forbidden"
	case NotFound:
		return "NotFound"
	default:
		return fmt.Sprintf("Decision(%d)", int(d))
	}
}

func Decide(rel Relation, action Action) Decision {
	if rel.owner {
		if action == ActionManageShares {
			return Allowed
		}
		return NotFound
	}

	if rel.access == AccessNone {
		return NotFound
	}

	switch action {
	case ActionView, ActionLeave:
		return Allowed
	case ActionEditContent:
		if rel.access >= AccessEdit {
			return Allowed
		}
		return Forbidden
	default:
		return Forbidden
	}
}
