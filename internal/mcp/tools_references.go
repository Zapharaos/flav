package mcp

import (
	"context"
	"errors"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/google/uuid"
)

type referenceKindInput struct {
	Kind string `json:"kind" jsonschema:"One of: cuisine, category, tag"`
}

type referenceListOutput struct {
	References []referenceDTO `json:"references"`
}

type referenceCreateInput struct {
	Kind  string `json:"kind" jsonschema:"One of: cuisine, category, tag"`
	Name  string `json:"name" jsonschema:"Display name (unique per kind, case-insensitive)"`
	Color string `json:"color,omitempty" jsonschema:"Optional hex color (categories/tags), e.g. #4F46E5"`
}

type referenceUpdateInput struct {
	ID    string `json:"id" jsonschema:"The reference id (UUID) to update"`
	Name  string `json:"name" jsonschema:"New display name"`
	Color string `json:"color,omitempty" jsonschema:"New hex color"`
}

type referenceIDInput struct {
	ID string `json:"id" jsonschema:"The reference id (UUID)"`
}

type referenceOutput struct {
	Reference referenceDTO `json:"reference"`
}

func toolReferenceList(ctx context.Context, _ *mcpsdk.CallToolRequest, in referenceKindInput) (*mcpsdk.CallToolResult, referenceListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, referenceListOutput{}, errUnauthenticated
	}
	if !recipes.IsValidKind(in.Kind) {
		return nil, referenceListOutput{}, fmt.Errorf("invalid kind %q", in.Kind)
	}
	refs, err := recipes.R().ListReferences(user.ID, in.Kind)
	if err != nil {
		return nil, referenceListOutput{}, toolErr(err, "reference_list")
	}
	return nil, referenceListOutput{References: toReferenceDTOs(refs)}, nil
}

func toolReferenceCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in referenceCreateInput) (*mcpsdk.CallToolResult, referenceOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, referenceOutput{}, errUnauthenticated
	}
	ref := recipes.Reference{Kind: in.Kind, Name: in.Name, Color: in.Color}
	if ok, err := ref.IsValid(); !ok {
		return nil, referenceOutput{}, err
	}
	id, err := recipes.R().CreateReference(user.ID, ref)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return nil, referenceOutput{}, fmt.Errorf("a %s named %q already exists", in.Kind, in.Name)
		}
		return nil, referenceOutput{}, toolErr(err, "reference_create")
	}
	ref.ID = id
	ref.UserID = user.ID
	return nil, referenceOutput{Reference: toReferenceDTO(ref)}, nil
}

func toolReferenceUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in referenceUpdateInput) (*mcpsdk.CallToolResult, referenceOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, referenceOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, referenceOutput{}, fmt.Errorf("invalid id %q", in.ID)
	}
	ref := recipes.Reference{ID: id, Name: in.Name, Color: in.Color}
	if ref.Name == "" {
		return nil, referenceOutput{}, recipes.ErrReferenceNameRequired
	}
	if err := recipes.R().UpdateReference(user.ID, ref); err != nil {
		switch {
		case errors.Is(err, recipes.ErrReferenceNotFound):
			return nil, referenceOutput{}, errors.New("reference not found")
		case utils.UniqueViolation(err) != nil:
			return nil, referenceOutput{}, fmt.Errorf("a reference named %q already exists", in.Name)
		default:
			return nil, referenceOutput{}, toolErr(err, "reference_update")
		}
	}
	ref.UserID = user.ID
	return nil, referenceOutput{Reference: toReferenceDTO(ref)}, nil
}

func toolReferenceDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in referenceIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, deleteOutput{}, fmt.Errorf("invalid id %q", in.ID)
	}
	if err := recipes.R().DeleteReference(user.ID, id); err != nil {
		if errors.Is(err, recipes.ErrReferenceNotFound) {
			return nil, deleteOutput{}, errors.New("reference not found")
		}
		return nil, deleteOutput{}, toolErr(err, "reference_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}
