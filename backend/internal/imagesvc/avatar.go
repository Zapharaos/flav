package imagesvc

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"

	"github.com/Zapharaos/flav-backend/internal/auth/users"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/google/uuid"
)

// UploadUserAvatar stores an image blob as the user's profile picture and records
// its key/MIME on the user row. Like the library images this is a single-image
// model: a new upload replaces any previous avatar (old blob removed best-effort).
//
// Validates the MIME type (server-side sniff, images only) and the per-file size
// limit before committing the metadata.
func UploadUserAvatar(userID uuid.UUID, fileName, mimeType string, src io.Reader) (users.User, error) {
	if storage.R() == nil {
		return users.User{}, ErrStorageUnavailable
	}

	// Server-side MIME sniffing: read the first 512 bytes, reconstruct the reader.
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
		return users.User{}, recipes.ErrMIMENotAllowed
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "avatars/" + userID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return users.User{}, err
	}
	if size > MaxImageBytes() {
		cleanupBlob(key)
		return users.User{}, recipes.ErrFileTooLarge
	}

	// Capture the previous avatar so we can drop its blob once the swap succeeds.
	prev, _, err := users.R().Get(userID)
	if err != nil {
		cleanupBlob(key)
		return users.User{}, err
	}

	if err := users.R().SetAvatar(userID, key, mimeType); err != nil {
		cleanupBlob(key)
		return users.User{}, err
	}

	if prev.AvatarKey != nil && *prev.AvatarKey != "" && *prev.AvatarKey != key {
		cleanupBlob(*prev.AvatarKey)
	}

	updated, _, err := users.R().Get(userID)
	if err != nil {
		return users.User{}, err
	}
	return updated, nil
}

// OpenUserAvatar returns the user's avatar metadata and a reader over its bytes.
// Returns recipes.ErrImageNotFound when the user has no avatar. The caller must
// Close the returned reader.
func OpenUserAvatar(userID uuid.UUID) (users.User, io.ReadCloser, error) {
	if storage.R() == nil {
		return users.User{}, nil, ErrStorageUnavailable
	}
	u, found, err := users.R().Get(userID)
	if err != nil {
		return users.User{}, nil, err
	}
	if !found || u.AvatarKey == nil || *u.AvatarKey == "" {
		return users.User{}, nil, recipes.ErrImageNotFound
	}
	rc, err := storage.R().Open(*u.AvatarKey)
	if err != nil {
		return users.User{}, nil, err
	}
	return u, rc, nil
}

// DeleteUserAvatar removes the user's avatar reference and its blob (best-effort).
// Idempotent: deleting a missing avatar is a no-op.
func DeleteUserAvatar(userID uuid.UUID) error {
	u, found, err := users.R().Get(userID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	if err := users.R().ClearAvatar(userID); err != nil {
		return err
	}
	if u.AvatarKey != nil && *u.AvatarKey != "" && storage.R() != nil {
		cleanupBlob(*u.AvatarKey)
	}
	return nil
}
