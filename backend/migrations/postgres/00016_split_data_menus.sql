-- +goose Up
-- Split the standalone data center into alliance conversion pages and distribution traffic pages.
-- Existing menu rows keep their IDs so current role grants stay attached after the path change.
UPDATE fx_menus AS menu
SET name='转化报表', path='/alliance/reports', parent_id=alliance.id, sort_order=25, icon='DataAnalysis', enabled=true
FROM fx_menus AS alliance
WHERE menu.path='/data/reports' AND alliance.path='/alliance';

UPDATE fx_menus AS menu
SET name='转化明细', path='/alliance/conversions', parent_id=alliance.id, sort_order=26, enabled=true
FROM fx_menus AS alliance
WHERE menu.path='/data/conversions' AND alliance.path='/alliance';

UPDATE fx_menus
SET sort_order=27
WHERE path='/alliance/postbacks';

UPDATE fx_menus AS menu
SET name='转化导出', path='/alliance/exports', parent_id=alliance.id, sort_order=28, icon='Download', enabled=true
FROM fx_menus AS alliance
WHERE menu.path='/data/exports' AND alliance.path='/alliance';

UPDATE fx_menus AS menu
SET name='点击明细', path='/distribution/clicks', parent_id=distribution.id, sort_order=38, enabled=true
FROM fx_menus AS distribution
WHERE menu.path='/data/clicks' AND distribution.path='/distribution';

INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '流量报表','/distribution/reports','TrendCharts',37,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,icon=EXCLUDED.icon,enabled=true;

INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '点击导出','/distribution/exports','Download',39,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,icon=EXCLUDED.icon,enabled=true;

UPDATE fx_menus SET enabled=false WHERE path='/data';

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code IN ('admin','operator') AND m.path IN ('/distribution/reports','/distribution/exports')
ON CONFLICT DO NOTHING;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code='finance' AND m.path IN ('/distribution','/distribution/reports','/distribution/clicks','/distribution/exports')
ON CONFLICT DO NOTHING;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code='channel' AND m.path IN ('/distribution','/distribution/reports')
ON CONFLICT DO NOTHING;

-- Verification:
-- SELECT name,path,enabled,sort_order FROM fx_menus WHERE path IN ('/data','/alliance/reports','/alliance/conversions','/alliance/exports','/distribution/reports','/distribution/clicks','/distribution/exports') ORDER BY path;
-- SELECT r.code,m.path FROM fx_role_menus rm JOIN fx_roles r ON r.id=rm.role_id JOIN fx_menus m ON m.id=rm.menu_id WHERE m.path LIKE '/alliance/%' OR m.path LIKE '/distribution/%' OR m.path='/data' ORDER BY r.code,m.path;

-- +goose Down
DELETE FROM fx_role_menus
WHERE menu_id IN (SELECT id FROM fx_menus WHERE path IN ('/distribution/reports','/distribution/exports'));

DELETE FROM fx_menus WHERE path IN ('/distribution/reports','/distribution/exports');

UPDATE fx_menus SET enabled=true WHERE path='/data';

UPDATE fx_menus AS menu
SET name='汇总报表', path='/data/reports', parent_id=data_root.id, sort_order=41, icon='DataAnalysis', enabled=true
FROM fx_menus AS data_root
WHERE menu.path='/alliance/reports' AND data_root.path='/data';

UPDATE fx_menus AS menu
SET name='转化明细', path='/data/conversions', parent_id=data_root.id, sort_order=43, enabled=true
FROM fx_menus AS data_root
WHERE menu.path='/alliance/conversions' AND data_root.path='/data';

UPDATE fx_menus AS menu
SET name='导出任务', path='/data/exports', parent_id=data_root.id, sort_order=44, icon='Download', enabled=true
FROM fx_menus AS data_root
WHERE menu.path='/alliance/exports' AND data_root.path='/data';

UPDATE fx_menus AS menu
SET name='点击明细', path='/data/clicks', parent_id=data_root.id, sort_order=42, enabled=true
FROM fx_menus AS data_root
WHERE menu.path='/distribution/clicks' AND data_root.path='/data';

UPDATE fx_menus SET sort_order=26 WHERE path='/alliance/postbacks';
