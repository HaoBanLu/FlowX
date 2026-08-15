-- +goose Up
DELETE FROM fx_menus
WHERE path IN (
  '/distribution/rule-test',
  '/distribution/decisions',
  '/data/trace',
  '/risk/clicks',
  '/system/roles',
  '/system/backup-policies',
  '/system/publications'
);

-- +goose Down
INSERT INTO fx_menus(name,path,icon,sort_order) VALUES
 ('规则测试','/distribution/rule-test','VideoPlay',35),
 ('分配决策','/distribution/decisions','Guide',37),
 ('链路查询','/data/trace','Search',43),
 ('风险点击','/risk/clicks','Warning',51),
 ('角色权限','/system/roles','Lock',62),
 ('自动备份策略','/system/backup-policies','Timer',65),
 ('配置发布记录','/system/publications','Document',66)
ON CONFLICT(path) DO NOTHING;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m WHERE r.code='admin'
ON CONFLICT DO NOTHING;
