-- +goose Up
UPDATE fx_menus child SET parent_id = parent.id
FROM fx_menus parent
WHERE
 (child.path LIKE '/alliance/%' AND parent.path='/alliance') OR
 (child.path LIKE '/distribution/%' AND parent.path='/distribution') OR
 (child.path LIKE '/data/%' AND parent.path='/data') OR
 (child.path LIKE '/risk/%' AND parent.path='/risk') OR
 (child.path LIKE '/system/%' AND parent.path='/system');

UPDATE fx_menus SET name='用户管理' WHERE path='/system/users';

-- +goose Down
UPDATE fx_menus SET parent_id=NULL WHERE path LIKE '/alliance/%' OR path LIKE '/distribution/%' OR path LIKE '/data/%' OR path LIKE '/risk/%' OR path LIKE '/system/%';
UPDATE fx_menus SET name='用户' WHERE path='/system/users';
