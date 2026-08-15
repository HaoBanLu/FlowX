-- +goose Up
WITH menu(name,path,icon,sort_order) AS (VALUES
 ('广告主','/alliance/advertisers','OfficeBuilding',21),('流量渠道','/alliance/channels','UserFilled',22),('Offer','/alliance/offers','Goods',23),('推广地址','/alliance/destinations','Link',24),
 ('转化明细','/alliance/conversions','Checked',25),('渠道 Postback','/alliance/postbacks','Connection',26),
 ('Tracking Link','/distribution/links','Link',31),('SmartLink','/distribution/smart-links','Share',32),('批量任务','/distribution/jobs','List',33),
 ('RuleSet','/distribution/rules','SetUp',34),('规则测试','/distribution/rule-test','VideoPlay',35),('域名端点','/distribution/domains','Monitor',36),('分配决策','/distribution/decisions','Guide',37),
 ('汇总报表','/data/reports','DataAnalysis',41),('点击明细','/data/clicks','Tickets',42),('链路查询','/data/trace','Search',43),('导出任务','/data/exports','Download',44),
 ('风险点击','/risk/clicks','Warning',51),('黑白名单','/risk/lists','CircleCheck',52),
 ('用户','/system/users','User',61),('角色权限','/system/roles','Lock',62),('任务中心','/system/jobs','Operation',63),('备份与恢复','/system/backups','FolderOpened',64),
 ('自动备份策略','/system/backup-policies','Timer',65),('配置发布记录','/system/publications','Document',66),('操作日志','/system/audit','Notebook',67),('系统状态','/system/status','Odometer',68)
)
INSERT INTO fx_menus(name,path,icon,sort_order) SELECT * FROM menu ON CONFLICT(path) DO NOTHING;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m WHERE r.code='admin' ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m WHERE r.code='operator' AND m.path NOT LIKE '/system/users%' AND m.path NOT LIKE '/system/roles%' AND m.path NOT LIKE '/system/backups%' AND m.path NOT LIKE '/system/backup-policies%' ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m WHERE r.code='finance' AND(m.path LIKE '/data/%' OR m.path='/alliance/conversions') ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m WHERE r.code='channel' AND m.path IN('/distribution/links','/data/reports','/alliance/conversions','/alliance/postbacks') ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM fx_menus WHERE sort_order BETWEEN 21 AND 68 AND path NOT IN('/dashboard','/alliance','/distribution','/data','/risk','/system');
