-- +goose Up
INSERT INTO fx_menus(name,path,icon,sort_order)VALUES('隐私删除','/system/privacy','Delete',69)ON CONFLICT(path)DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)SELECT r.id,m.id FROM fx_roles r,fx_menus m WHERE r.code='admin' AND m.path='/system/privacy' ON CONFLICT DO NOTHING;
-- +goose Down
DELETE FROM fx_menus WHERE path='/system/privacy';
