ALTER TABLE user_roles DROP CONSTRAINT user_roles_role_check;

UPDATE user_roles SET role='org_admin' WHERE user_id=2;
UPDATE user_roles SET role='developer' WHERE user_id=4;
UPDATE users SET email='developer@demo.test', display_name='开发者' WHERE id=4;

INSERT INTO users(id, email, password_hash, display_name) VALUES
    (1, 'owner@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', 'Owner'),
    (3, 'finance@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '财务管理员'),
    (5, 'seat@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '席位用户'),
    (6, 'auditor@demo.test', '$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6', '审计员');

INSERT INTO user_roles(user_id, role) VALUES
    (1, 'org_owner'), (3, 'finance'), (5, 'seat_user'), (6, 'auditor');

ALTER TABLE user_roles ADD CONSTRAINT user_roles_role_check
    CHECK (role IN ('org_owner','org_admin','finance','developer','seat_user','auditor'));
