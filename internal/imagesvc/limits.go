package imagesvc

import "github.com/spf13/viper"

// MaxImageBytes returns the configured per-file size limit for images in bytes.
func MaxImageBytes() int64 {
	mb := viper.GetInt64("storage.max_upload_mb")
	if mb <= 0 {
		mb = 10
	}
	return mb << 20
}

// MaxVideoBytes returns the configured per-file size limit for videos in bytes.
func MaxVideoBytes() int64 {
	mb := viper.GetInt64("storage.max_video_upload_mb")
	if mb <= 0 {
		mb = 200
	}
	return mb << 20
}

// MaxImagesPerRecipe returns the maximum number of non-video images allowed per recipe.
func MaxImagesPerRecipe() int {
	n := viper.GetInt("storage.max_images_per_recipe")
	if n <= 0 {
		n = 20
	}
	return n
}

// MaxVideosPerRecipe returns the maximum number of videos allowed per recipe.
func MaxVideosPerRecipe() int {
	n := viper.GetInt("storage.max_videos_per_recipe")
	if n <= 0 {
		n = 5
	}
	return n
}

// MaxUserStorageBytes returns the per-user total storage quota in bytes.
// A value of 0 means the quota is disabled (unlimited).
func MaxUserStorageBytes() int64 {
	mb := viper.GetInt64("storage.max_user_quota_mb")
	if mb <= 0 {
		return 0
	}
	return mb << 20
}

// AllowedImageMIMEs returns the whitelist of accepted image MIME types.
func AllowedImageMIMEs() []string {
	mimes := viper.GetStringSlice("storage.allowed_image_mimes")
	if len(mimes) == 0 {
		return []string{"image/jpeg", "image/png", "image/webp", "image/gif"}
	}
	return mimes
}

// AllowedVideoMIMEs returns the whitelist of accepted video MIME types.
func AllowedVideoMIMEs() []string {
	mimes := viper.GetStringSlice("storage.allowed_video_mimes")
	if len(mimes) == 0 {
		return []string{"video/mp4", "video/webm"}
	}
	return mimes
}

// LimitsInfo is the response payload of GET /api/v1/limits.
type LimitsInfo struct {
	MaxImageSizeMB     int64    `json:"maxImageSizeMB"`
	MaxVideoSizeMB     int64    `json:"maxVideoSizeMB"`
	MaxImagesPerRecipe int      `json:"maxImagesPerRecipe"`
	MaxVideosPerRecipe int      `json:"maxVideosPerRecipe"`
	MaxUserStorageMB   int64    `json:"maxUserStorageMB"` // 0 = unlimited
	AllowedImageMIMEs  []string `json:"allowedImageMimes"`
	AllowedVideoMIMEs  []string `json:"allowedVideoMimes"`
}

// GetLimitsInfo returns the current upload limits read from config.
func GetLimitsInfo() LimitsInfo {
	return LimitsInfo{
		MaxImageSizeMB:     MaxImageBytes() >> 20,
		MaxVideoSizeMB:     MaxVideoBytes() >> 20,
		MaxImagesPerRecipe: MaxImagesPerRecipe(),
		MaxVideosPerRecipe: MaxVideosPerRecipe(),
		MaxUserStorageMB:   viper.GetInt64("storage.max_user_quota_mb"),
		AllowedImageMIMEs:  AllowedImageMIMEs(),
		AllowedVideoMIMEs:  AllowedVideoMIMEs(),
	}
}
