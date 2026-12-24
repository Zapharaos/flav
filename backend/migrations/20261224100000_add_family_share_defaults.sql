-- +goose Up
-- +goose StatementBegin
-- What a member shares by default with the family when creating something.
ALTER TABLE family_members
    ADD COLUMN share_recipes  BOOLEAN NOT NULL DEFAULT TRUE, -- recipes and collections
    ADD COLUMN share_planning BOOLEAN NOT NULL DEFAULT TRUE; -- menus, shopping lists and wishes
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE family_members
    DROP COLUMN share_recipes,
    DROP COLUMN share_planning;
-- +goose StatementEnd
