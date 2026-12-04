CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_roles (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT user_roles_role_check CHECK (role IN ('org_owner','org_admin','finance','developer','seat_user','auditor')),
    CONSTRAINT user_roles_user_unique UNIQUE (user_id)
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE api_keys (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    key_prefix TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO users(id, email, password_hash, display_name) VALUES
    (1, 'owner@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', 'Owner'),
    (2, 'admin@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '管理员'),
    (3, 'finance@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '财务管理员'),
    (4, 'developer@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '开发者'),
    (5, 'seat@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '席位用户'),
    (6, 'auditor@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '审计员');

INSERT INTO user_roles(user_id, role) VALUES
    (1, 'org_owner'),
    (2, 'org_admin'),
    (3, 'finance'),
    (4, 'developer'),
    (5, 'seat_user'),
    (6, 'auditor');

SELECT setval('users_id_seq', 100, false);
