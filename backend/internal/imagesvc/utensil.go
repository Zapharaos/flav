package imagesvc

import (
	"io"
	"path/filepath"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/google/uuid"
)

// UploadUtensilImage stores the blob then records its metadata against a shared
// utensil (admin-managed). Rolls back the blob on metadata failure.
func UploadUtensilImage(userID, utensilID uuid.UUID, fileName, mimeType string, src io.Reader) (recipes.UtensilImage, error) {
	if storage.R() == nil {
		return recipes.UtensilImage{}, ErrStorageUnavailable
	}

	mimeType, src = sniffMIME(mimeType, src)
	if !containsMIME(AllowedImageMIMEs(), mimeType) {
		return recipes.UtensilImage{}, recipes.ErrMIMENotAllowed
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "utensils/" + utensilID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return recipes.UtensilImage{}, err
	}

	// Single-image model: an upload replaces any existing image for this utensil.
	removeExistingUtensilImages(utensilID)

	uid := userID
	img := recipes.UtensilImage{
		ID:         imgID,
		UtensilID:  utensilID,
		UserID:     &uid,
		FileName:   fileName,
		StorageKey: key,
		MimeType:   mimeType,
		SizeBytes:  size,
	}

	if err := recipes.R().CreateUtensilImage(img); err != nil {
		cleanupBlob(key)
		return recipes.UtensilImage{}, err
	}
	return img, nil
}

// OpenUtensilImage returns a utensil image's metadata and a reader over its bytes.
// The caller must Close the returned reader.
func OpenUtensilImage(imageID uuid.UUID) (recipes.UtensilImage, io.ReadCloser, error) {
	if storage.R() == nil {
		return recipes.UtensilImage{}, nil, ErrStorageUnavailable
	}
	img, found, err := recipes.R().GetUtensilImage(imageID)
	if err != nil {
		return recipes.UtensilImage{}, nil, err
	}
	if !found {
		return recipes.UtensilImage{}, nil, recipes.ErrUtensilImageNotFound
	}
	rc, err := storage.R().Open(img.StorageKey)
	if err != nil {
		return recipes.UtensilImage{}, nil, err
	}
	return img, rc, nil
}
