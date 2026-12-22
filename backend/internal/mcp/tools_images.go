package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"

	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/google/uuid"
)

type imageListInput struct {
	RecipeID string `json:"recipeId" jsonschema:"The recipe id (UUID) whose images to list"`
}

type imageListOutput struct {
	Images []recipeImageDTO `json:"images"`
}

type imageReadInput struct {
	ImageID  string `json:"imageId" jsonschema:"The image id (UUID)"`
	RecipeID string `json:"recipeId,omitempty" jsonschema:"The recipe id (UUID); required when the recipe is not the user's own"`
}

type imageIDInput struct {
	ImageID string `json:"imageId" jsonschema:"The image id (UUID)"`
}

type imageReadOutput struct {
	FileName      string `json:"fileName"`
	MimeType      string `json:"mimeType,omitempty"`
	SizeBytes     int64  `json:"sizeBytes"`
	ContentBase64 string `json:"contentBase64" jsonschema:"Base64-encoded image bytes"`
}

type imageUploadInput struct {
	RecipeID      string `json:"recipeId" jsonschema:"The recipe id (UUID) to attach the image to"`
	Role          string `json:"role,omitempty" jsonschema:"Image role: cover, gallery, step or video (default gallery)"`
	StepID        string `json:"stepId,omitempty" jsonschema:"Step id (UUID); required when role=step"`
	FileName      string `json:"fileName" jsonschema:"Original file name, e.g. dish.jpg or clip.mp4"`
	MimeType      string `json:"mimeType,omitempty" jsonschema:"MIME type, e.g. image/jpeg or video/mp4"`
	ContentBase64 string `json:"contentBase64" jsonschema:"Base64-encoded image or video bytes"`
}

type imageOutput struct {
	Image recipeImageDTO `json:"image"`
}

func toolImageList(ctx context.Context, _ *mcpsdk.CallToolRequest, in imageListInput) (*mcpsdk.CallToolResult, imageListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, imageListOutput{}, errUnauthenticated
	}
	recipeID, err := uuid.Parse(in.RecipeID)
	if err != nil {
		return nil, imageListOutput{}, fmt.Errorf("invalid recipeId %q", in.RecipeID)
	}
	ownerID, err := recipeOwner(user.ID, recipeID, "image_list")
	if err != nil {
		return nil, imageListOutput{}, err
	}
	list, err := recipes.R().ListRecipeImages(ownerID, recipeID)
	if err != nil {
		return nil, imageListOutput{}, toolErr(err, "image_list")
	}
	dtos := make([]recipeImageDTO, 0, len(list))
	for _, img := range list {
		dtos = append(dtos, toRecipeImageDTO(img))
	}
	return nil, imageListOutput{Images: dtos}, nil
}

// recipeOwner returns the owner of a recipe the user can read. The images are stored under it.
func recipeOwner(userID, recipeID uuid.UUID, op string) (uuid.UUID, error) {
	rec, _, found, err := recipes.R().GetSharedRecipe(userID, recipeID)
	if err != nil {
		return uuid.Nil, toolErr(err, op)
	}
	if !found {
		return uuid.Nil, errors.New("recipe not found")
	}
	return rec.UserID, nil
}

func toolImageRead(ctx context.Context, _ *mcpsdk.CallToolRequest, in imageReadInput) (*mcpsdk.CallToolResult, imageReadOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, imageReadOutput{}, errUnauthenticated
	}
	imageID, err := uuid.Parse(in.ImageID)
	if err != nil {
		return nil, imageReadOutput{}, fmt.Errorf("invalid imageId %q", in.ImageID)
	}

	ownerID, recipeID := user.ID, uuid.Nil
	if in.RecipeID != "" {
		if recipeID, err = uuid.Parse(in.RecipeID); err != nil {
			return nil, imageReadOutput{}, fmt.Errorf("invalid recipeId %q", in.RecipeID)
		}
		if ownerID, err = recipeOwner(user.ID, recipeID, "image_read"); err != nil {
			return nil, imageReadOutput{}, err
		}
	}

	img, rc, err := imagesvc.OpenRecipeImage(ownerID, imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrRecipeImageNotFound) {
			return nil, imageReadOutput{}, errors.New("image not found")
		}
		return nil, imageReadOutput{}, toolErr(err, "image_read")
	}
	defer rc.Close()
	// Access was checked on this recipe only, not on the others of its owner.
	if recipeID != uuid.Nil && img.RecipeID != recipeID {
		return nil, imageReadOutput{}, errors.New("image not found")
	}

	maxRead := imagesvc.MaxImageBytes()
	if img.Role == recipes.ImageVideo {
		maxRead = imagesvc.MaxVideoBytes()
	}
	if img.SizeBytes > maxRead {
		return nil, imageReadOutput{}, fmt.Errorf("media file is too large to read inline (%d bytes); download it via the HTTP API instead", img.SizeBytes)
	}

	data, err := io.ReadAll(io.LimitReader(rc, maxRead))
	if err != nil {
		return nil, imageReadOutput{}, toolErr(err, "image_read")
	}
	return nil, imageReadOutput{
		FileName:      img.FileName,
		MimeType:      img.MimeType,
		SizeBytes:     img.SizeBytes,
		ContentBase64: base64.StdEncoding.EncodeToString(data),
	}, nil
}

func toolImageUpload(ctx context.Context, _ *mcpsdk.CallToolRequest, in imageUploadInput) (*mcpsdk.CallToolResult, imageOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, imageOutput{}, errUnauthenticated
	}
	recipeID, err := uuid.Parse(in.RecipeID)
	if err != nil {
		return nil, imageOutput{}, fmt.Errorf("invalid recipeId %q", in.RecipeID)
	}

	role := in.Role
	if role == "" {
		role = recipes.ImageGallery
	}
	if !recipes.IsValidImageRole(role) {
		return nil, imageOutput{}, fmt.Errorf("invalid image role %q", role)
	}

	var stepID *uuid.UUID
	if in.StepID != "" {
		id, err := uuid.Parse(in.StepID)
		if err != nil {
			return nil, imageOutput{}, fmt.Errorf("invalid stepId %q", in.StepID)
		}
		stepID = &id
	}
	if role == recipes.ImageStep && stepID == nil {
		return nil, imageOutput{}, errors.New("stepId is required when role=step")
	}

	data, err := base64.StdEncoding.DecodeString(in.ContentBase64)
	if err != nil {
		return nil, imageOutput{}, fmt.Errorf("invalid base64 content: %w", err)
	}
	isVideo := in.Role == recipes.ImageVideo
	maxBytes := imagesvc.MaxImageBytes()
	if isVideo {
		maxBytes = imagesvc.MaxVideoBytes()
	}
	if int64(len(data)) > maxBytes {
		return nil, imageOutput{}, fmt.Errorf("file too large (max %d bytes)", maxBytes)
	}

	img, err := imagesvc.UploadRecipeImage(user.ID, recipeID, stepID, role, in.FileName, in.MimeType, bytes.NewReader(data))
	if err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			if stepID != nil {
				return nil, imageOutput{}, errors.New("recipe not found, or the step is not one of its steps")
			}
			return nil, imageOutput{}, errors.New("recipe not found")
		}
		if errors.Is(err, recipes.ErrMIMENotAllowed) {
			allowed := imagesvc.AllowedImageMIMEs()
			if isVideo {
				allowed = imagesvc.AllowedVideoMIMEs()
			}
			return nil, imageOutput{}, fmt.Errorf("%w, accepted: %s", recipes.ErrMIMENotAllowed, strings.Join(allowed, ", "))
		}
		return nil, imageOutput{}, toolErr(err, "image_upload")
	}
	return nil, imageOutput{Image: toRecipeImageDTO(img)}, nil
}

func toolImageDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in imageIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	imageID, err := uuid.Parse(in.ImageID)
	if err != nil {
		return nil, deleteOutput{}, fmt.Errorf("invalid imageId %q", in.ImageID)
	}

	img, err := recipes.R().DeleteRecipeImage(user.ID, imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrRecipeImageNotFound) {
			return nil, deleteOutput{}, errors.New("image not found")
		}
		return nil, deleteOutput{}, toolErr(err, "image_delete")
	}
	if storage.R() != nil {
		if delErr := storage.R().Delete(img.StorageKey); delErr != nil {
			zap.L().Warn("mcp: delete recipe image blob failed", zap.String("key", img.StorageKey), zap.Error(delErr))
		}
	}
	return nil, deleteOutput{Deleted: true}, nil
}

// toRecipeImageDTO maps a single recipe image (used by the image tools).
func toRecipeImageDTO(img recipes.RecipeImage) recipeImageDTO {
	d := recipeImageDTO{
		ID: img.ID.String(), Role: img.Role, FileName: img.FileName,
		MimeType: img.MimeType, SizeBytes: img.SizeBytes,
	}
	if img.StepID != nil {
		d.StepID = img.StepID.String()
	}
	return d
}
