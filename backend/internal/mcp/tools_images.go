package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"

	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipeimport"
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
	URL           string `json:"url,omitempty" jsonschema:"Public http(s) address of the file, which the server downloads; send either url or contentBase64"`
	ContentBase64 string `json:"contentBase64,omitempty" jsonschema:"Base64-encoded image or video bytes; send either url or contentBase64"`
}

type imageUpdateInput struct {
	ImageID  string `json:"imageId" jsonschema:"The image id (UUID)"`
	Role     string `json:"role,omitempty" jsonschema:"cover or gallery; the previous cover goes back to the gallery"`
	Position *int   `json:"position,omitempty" jsonschema:"New rank among the images of the recipe, 0 being the first; the others shift"`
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

// download is replaced in the tests: it refuses the private address of a test server.
var download = recipeimport.Download

// downloadFile returns the file at a web address, or an error that guides the agent.
func downloadFile(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	data, err := download(ctx, url, maxBytes)
	if errors.Is(err, recipeimport.ErrLinkInvalid) {
		return nil, errors.New("invalid url: it must be a complete http or https address")
	}
	if err != nil {
		return nil, fmt.Errorf("the file could not be downloaded from url: the address must be public and the file at most %d bytes", maxBytes)
	}
	return data, nil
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

	if (in.URL == "") == (in.ContentBase64 == "") {
		return nil, imageOutput{}, errors.New("send either url or contentBase64")
	}
	isVideo := in.Role == recipes.ImageVideo
	maxBytes := imagesvc.MaxImageBytes()
	if isVideo {
		maxBytes = imagesvc.MaxVideoBytes()
	}
	var data []byte
	if in.URL != "" {
		if data, err = downloadFile(ctx, in.URL, maxBytes); err != nil {
			return nil, imageOutput{}, err
		}
	} else if data, err = base64.StdEncoding.DecodeString(in.ContentBase64); err != nil {
		return nil, imageOutput{}, fmt.Errorf("invalid base64 content: %w", err)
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

func toolImageUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in imageUpdateInput) (*mcpsdk.CallToolResult, imageListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, imageListOutput{}, errUnauthenticated
	}
	imageID, err := parseID("imageId", in.ImageID)
	if err != nil {
		return nil, imageListOutput{}, err
	}
	if in.Role == "" && in.Position == nil {
		return nil, imageListOutput{}, errors.New("nothing to change: send role or position")
	}
	if in.Role != "" && in.Role != recipes.ImageCover && in.Role != recipes.ImageGallery {
		return nil, imageListOutput{}, fmt.Errorf("invalid role %q: an image can only become cover or gallery", in.Role)
	}

	img, found, err := recipes.R().GetRecipeImage(user.ID, imageID)
	if err != nil {
		return nil, imageListOutput{}, toolErr(err, "image_update")
	}
	if !found {
		return nil, imageListOutput{}, errors.New("image not found")
	}
	if in.Role != "" && (img.Role == recipes.ImageStep || img.Role == recipes.ImageVideo) {
		return nil, imageListOutput{}, fmt.Errorf("the role of a %s file cannot change", img.Role)
	}
	list, err := recipes.R().ListRecipeImages(user.ID, img.RecipeID)
	if err != nil {
		return nil, imageListOutput{}, toolErr(err, "image_update")
	}
	if in.Position != nil && (*in.Position < 0 || *in.Position >= len(list)) {
		return nil, imageListOutput{}, fmt.Errorf("position must be between 0 and %d", len(list)-1)
	}

	patch := func(id uuid.UUID, p recipes.RecipeImagePatch) error {
		if _, err := recipes.R().PatchRecipeImage(user.ID, id, p); err != nil {
			return toolErr(err, "image_update")
		}
		return nil
	}
	if in.Role == recipes.ImageCover {
		gallery := recipes.ImageGallery
		for _, other := range list {
			if other.ID != imageID && other.Role == recipes.ImageCover {
				if err := patch(other.ID, recipes.RecipeImagePatch{Role: &gallery}); err != nil {
					return nil, imageListOutput{}, err
				}
			}
		}
	}
	if in.Role != "" {
		if err := patch(imageID, recipes.RecipeImagePatch{Role: &in.Role}); err != nil {
			return nil, imageListOutput{}, err
		}
	}
	if in.Position != nil {
		// Uploads all get position 0: number the whole list.
		list = slices.DeleteFunc(list, func(other recipes.RecipeImage) bool { return other.ID == imageID })
		for i, moved := range slices.Insert(list, *in.Position, img) {
			if moved.Position == i {
				continue
			}
			if err := patch(moved.ID, recipes.RecipeImagePatch{Position: &i}); err != nil {
				return nil, imageListOutput{}, err
			}
		}
	}
	return toolImageList(ctx, nil, imageListInput{RecipeID: img.RecipeID.String()})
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
		if delErr := imagesvc.DeleteBlob(img.StorageKey); delErr != nil {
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
