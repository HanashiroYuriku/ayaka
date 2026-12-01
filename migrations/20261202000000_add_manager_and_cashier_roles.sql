-- +goose Up
-- Roles used by the frontend contract: admin, manager, cashier, user.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'manager', 'cashier', 'user'));

-- +goose Down
-- Users with the new roles fall back to the least-privileged role.
UPDATE users SET role = 'user' WHERE role IN ('manager', 'cashier');
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'user'));
