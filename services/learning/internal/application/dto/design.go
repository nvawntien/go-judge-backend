package dto

import (
	"encoding/json"
	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/domain"
	"unicode/utf8"
)

type DesignCommand struct {
	Action      string          `json:"action"`
	ID          uuid.UUID       `json:"id"`
	ChallengeID uuid.UUID       `json:"challenge_id,omitempty"`
	Brief       *domain.Brief   `json:"brief,omitempty"`
	Rubric      []string        `json:"rubric,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	Drawing     *domain.Drawing `json:"drawing,omitempty"`
	Grade       *domain.Grade   `json:"grade,omitempty"`
}
type Studio struct {
	Staff      bool               `json:"staff"`
	CanPropose bool               `json:"can_propose"`
	Challenges []domain.Challenge `json:"challenges"`
	Answers    []domain.Answer    `json:"answers"`
	Next       string             `json:"next,omitempty"`
}

// Reject ambiguous commands before JSON decoding can coerce null marks to zero,
// fold key case, or silently replace duplicate fields.
func (d *DesignCommand) UnmarshalJSON(raw []byte) error {
	type wire DesignCommand
	var v wire
	if !utf8.Valid(raw) || json.Unmarshal(raw, &v) != nil {
		return domain.ErrInvalid
	}
	args := map[string][]string{"propose": {"brief"}, "approve": {"rubric"}, "reject": {"reason"}, "submit": {"challenge_id", "drawing"}, "grade": {"grade"}}
	keys, ok := args[v.Action]
	if !ok {
		return domain.ErrInvalid
	}
	fields, err := exact(raw, append(keys, "action", "id")...)
	if err != nil {
		return err
	}
	if string(fields["id"]) != `"`+v.ID.String()+`"` || v.ID == uuid.Nil {
		return domain.ErrInvalid
	}
	switch v.Action {
	case "propose":
		_, err = exact(fields["brief"], "title", "prompt", "reference", "rubric")
	case "grade":
		g, e := exact(fields["grade"], "scores", "feedback")
		if e != nil {
			return e
		}
		var marks []*int
		if json.Unmarshal(g["scores"], &marks) != nil || len(marks) != 5 {
			return domain.ErrInvalid
		}
		for _, m := range marks {
			if m == nil {
				return domain.ErrInvalid
			}
		}
	case "submit":
		if string(fields["challenge_id"]) != `"`+v.ChallengeID.String()+`"` || v.ChallengeID == uuid.Nil {
			return domain.ErrInvalid
		}
		b, e := exact(fields["drawing"], "nodes", "edges", "explanation")
		if e != nil {
			return e
		}
		for name, attrs := range map[string][]string{"nodes": {"id", "label", "x", "y"}, "edges": {"from", "to", "label"}} {
			var items []json.RawMessage
			if json.Unmarshal(b[name], &items) != nil {
				return domain.ErrInvalid
			}
			for _, item := range items {
				if _, e := exact(item, attrs...); e != nil {
					return e
				}
			}
		}
	}
	if err == nil {
		*d = DesignCommand(v)
	}
	return err
}
func exact(raw []byte, keys ...string) (map[string]json.RawMessage, error) {
	fields, err := strictObject(raw, keys...)
	if err != nil || len(fields) != len(keys) {
		return nil, domain.ErrInvalid
	}
	return fields, nil
}
