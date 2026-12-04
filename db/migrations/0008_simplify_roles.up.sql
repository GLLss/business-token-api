ALTER TABLE user_roles DROP CONSTRAINT user_roles_role_check;

UPDATE operation_audits SET actor_user_id=2 WHERE actor_user_id IN (1, 3, 5, 6);
UPDATE operation_audits SET target_user_id=2 WHERE target_user_id IN (1, 3, 5, 6);

DELETE FROM users WHERE id IN (1, 3, 5, 6);

UPDATE user_roles SET role='admin' WHERE user_id=2;
UPDATE user_roles SET role='user' WHERE user_id=4;
UPDATE users SET email='user@demo.test', display_name='普通用户' WHERE id=4;

ALTER TABLE user_roles ADD CONSTRAINT user_roles_role_check
    CHECK (role IN ('admin','user'));
