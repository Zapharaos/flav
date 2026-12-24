-- +goose Up
-- +goose StatementBegin
-- The recipe someone started from to make their own version. NULL for a plain recipe.
ALTER TABLE recipes
    ADD COLUMN original_id UUID REFERENCES recipes (id) ON DELETE SET NULL;
CREATE INDEX idx_recipes_original ON recipes (original_id) WHERE original_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE recipes
    DROP COLUMN original_id;
-- +goose StatementEnd
