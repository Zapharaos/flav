-- +goose Up
-- Add 'owner' to the role vocabulary and promote each group's earliest member.
ALTER TABLE family_members DROP CONSTRAINT IF EXISTS family_members_role_check;
ALTER TABLE family_members DROP CONSTRAINT IF EXISTS chk_family_members_role;
ALTER TABLE family_members ADD CONSTRAINT chk_family_members_role
    CHECK (role IN ('owner', 'admin', 'member'));

-- The group creator is the member with the earliest joined_at per group.
UPDATE family_members
SET role = 'owner'
WHERE id IN (
    SELECT DISTINCT ON (family_group_id) id
    FROM family_members
    ORDER BY family_group_id, joined_at
);

-- +goose Down
-- Revert owners back to admin before dropping the value from the constraint.
UPDATE family_members SET role = 'admin' WHERE role = 'owner';
ALTER TABLE family_members DROP CONSTRAINT IF EXISTS chk_family_members_role;
ALTER TABLE family_members ADD CONSTRAINT chk_family_members_role
    CHECK (role IN ('admin', 'member'));
