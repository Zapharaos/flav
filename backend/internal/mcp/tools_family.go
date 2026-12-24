package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type familyDTO struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Members []string  `json:"members" jsonschema:"Names of the members, the user included"`
}

type familyListOutput struct {
	Families []familyDTO `json:"families"`
}

func toolFamilyList(ctx context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, familyListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, familyListOutput{}, errUnauthenticated
	}
	groups, err := family.R().ListMyFamilies(user.ID)
	if err != nil {
		return nil, familyListOutput{}, toolErr(err, "family_list")
	}
	out := familyListOutput{Families: make([]familyDTO, 0, len(groups))}
	for _, g := range groups {
		members := make([]string, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, m.UserName)
		}
		out.Families = append(out.Families, familyDTO{ID: g.ID, Name: g.Name, Members: members})
	}
	return nil, out, nil
}

// parseFamilyIDs maps the (private, familyIds) pair of the tools onto the FamilyIDs of the
// domain payloads: private wins and yields an empty slice (no family sees the item); an
// explicit list is used once checked, as the repositories trust it; otherwise nil, meaning
// "the user's default families" on create and "leave unchanged" on update.
func parseFamilyIDs(userID uuid.UUID, private bool, familyIDs []string) (*[]uuid.UUID, error) {
	if private {
		return &[]uuid.UUID{}, nil
	}
	if len(familyIDs) == 0 {
		return nil, nil
	}
	mine, err := family.R().ListMemberContexts(userID)
	if err != nil {
		return nil, toolErr(err, "family_list")
	}
	ids := make([]uuid.UUID, 0, len(familyIDs))
	for _, raw := range familyIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, errors.New("invalid familyIds entry: " + raw)
		}
		if !slices.ContainsFunc(mine, func(m family.MemberContext) bool { return m.GroupID == id }) {
			return nil, fmt.Errorf("the user is not a member of family %s: see family_list", id)
		}
		ids = append(ids, id)
	}
	return &ids, nil
}
