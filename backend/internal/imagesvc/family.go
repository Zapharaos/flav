package imagesvc

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"

	"github.com/Zapharaos/flav-backend/internal/family"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/google/uuid"
)

// UploadFamilyGroupAvatar stores an image blob as the group's avatar and records
// its key/MIME on the group row. Single-image model: a new upload replaces any
// previous avatar (old blob removed best-effort).
func UploadFamilyGroupAvatar(groupID uuid.UUID, fileName, mimeType string, src io.Reader) (family.FamilyGroup, error) {
	if storage.R() == nil {
		return family.FamilyGroup{}, ErrStorageUnavailable
	}

	buf := make([]byte, 512)
	n, _ := io.ReadFull(src, buf)
	detected := http.DetectContentType(buf[:n])
	src = io.MultiReader(bytes.NewReader(buf[:n]), src)

	if detected != "application/octet-stream" {
		mimeType = detected
	} else if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	if !containsMIME(AllowedImageMIMEs(), mimeType) {
		return family.FamilyGroup{}, recipes.ErrMIMENotAllowed
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "family-groups/" + groupID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return family.FamilyGroup{}, err
	}
	if size > MaxImageBytes() {
		cleanupBlob(key)
		return family.FamilyGroup{}, recipes.ErrFileTooLarge
	}

	// Drop the previous avatar blob before committing the new key.
	prev, found, err := family.R().GetGroup(groupID)
	if err != nil {
		cleanupBlob(key)
		return family.FamilyGroup{}, err
	}

	if err := family.R().SetAvatar(groupID, key, mimeType); err != nil {
		cleanupBlob(key)
		return family.FamilyGroup{}, err
	}

	if found && prev.AvatarKey != nil && *prev.AvatarKey != "" && *prev.AvatarKey != key {
		cleanupBlob(*prev.AvatarKey)
	}

	updated, _, err := family.R().GetGroup(groupID)
	if err != nil {
		return family.FamilyGroup{}, err
	}
	return updated, nil
}

// OpenFamilyGroupAvatar returns the group's avatar metadata and a reader over its
// bytes. Returns recipes.ErrImageNotFound when the group has no avatar. The caller
// must Close the returned reader.
func OpenFamilyGroupAvatar(groupID uuid.UUID) (family.FamilyGroup, io.ReadCloser, error) {
	if storage.R() == nil {
		return family.FamilyGroup{}, nil, ErrStorageUnavailable
	}
	g, found, err := family.R().GetGroup(groupID)
	if err != nil {
		return family.FamilyGroup{}, nil, err
	}
	if !found || g.AvatarKey == nil || *g.AvatarKey == "" {
		return family.FamilyGroup{}, nil, recipes.ErrImageNotFound
	}
	rc, err := storage.R().Open(*g.AvatarKey)
	if err != nil {
		return family.FamilyGroup{}, nil, err
	}
	return g, rc, nil
}

// DeleteFamilyGroupAvatar removes the group's avatar reference and its blob
// (best-effort). Idempotent: deleting a missing avatar is a no-op.
func DeleteFamilyGroupAvatar(groupID uuid.UUID) error {
	g, found, err := family.R().GetGroup(groupID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	if err := family.R().ClearAvatar(groupID); err != nil {
		return err
	}
	if g.AvatarKey != nil && *g.AvatarKey != "" && storage.R() != nil {
		cleanupBlob(*g.AvatarKey)
	}
	return nil
}
