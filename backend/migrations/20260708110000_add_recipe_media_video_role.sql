-- +goose Up
-- Add 'video' to the recipe_images role CHECK constraint so that videos can be
-- stored alongside images in the same media table (cover/gallery/step/video).
ALTER TABLE recipe_images DROP CONSTRAINT recipe_images_role_check;
ALTER TABLE recipe_images ADD CONSTRAINT recipe_images_role_check
    CHECK (role IN ('cover', 'gallery', 'step', 'video'));

-- +goose Down
ALTER TABLE recipe_images DROP CONSTRAINT recipe_images_role_check;
ALTER TABLE recipe_images ADD CONSTRAINT recipe_images_role_check
    CHECK (role IN ('cover', 'gallery', 'step'));
