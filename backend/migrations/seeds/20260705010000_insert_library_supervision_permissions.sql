-- +goose Up
-- +goose StatementBegin
-- Read/supervision permissions for the shared ingredient & utensil libraries.
-- (Merge reuses the existing admin.<lib>.delete permission.)
insert into public.permissions ("value", description, scope)
values ('admin.ingredients.list', 'List/supervise shared ingredients', 'admin'),
       ('admin.utensils.list', 'List/supervise shared utensils', 'admin')
ON CONFLICT (value) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM permissions WHERE "value" IN ('admin.ingredients.list', 'admin.utensils.list');
-- +goose StatementEnd
