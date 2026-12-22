-- +goose Up
-- +goose StatementBegin
-- Read access to the image-autofetch trace log (Wikimedia fetch attempts: status,
-- errors, history) exposed by the admin observability screen.
insert into public.permissions ("value", description, scope)
values ('admin.library.images.read', 'Read the image-autofetch trace log', 'admin')
ON CONFLICT (value) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM permissions WHERE "value" = 'admin.library.images.read';
-- +goose StatementEnd
