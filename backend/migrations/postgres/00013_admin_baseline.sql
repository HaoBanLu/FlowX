-- +goose Up
CREATE TABLE fx_risk_reviews (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  click_id uuid NOT NULL UNIQUE,
  disposition varchar(16) NOT NULL CHECK (disposition IN ('observe','allow','block')),
  note varchar(1000) NOT NULL DEFAULT '',
  reviewed_by uuid NOT NULL REFERENCES fx_users(id),
  reviewed_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_risk_reviews_disposition_reviewed ON fx_risk_reviews(disposition, reviewed_at DESC);

UPDATE fx_menus conversion
SET path='/data/conversions', parent_id=data_root.id, sort_order=43
FROM fx_menus data_root
WHERE conversion.path='/alliance/conversions' AND data_root.path='/data';

DELETE FROM fx_menus WHERE path='/system/jobs';

INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '风险事件','/risk/events','Warning',51,id FROM fx_menus WHERE path='/risk'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code IN('admin','operator') AND m.path='/risk/events'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM fx_menus WHERE path='/risk/events';

INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '任务中心','/system/jobs','Operation',62,id FROM fx_menus WHERE path='/system'
ON CONFLICT(path) DO NOTHING;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code IN('admin','operator') AND m.path='/system/jobs'
ON CONFLICT DO NOTHING;

UPDATE fx_menus conversion
SET path='/alliance/conversions', parent_id=alliance_root.id, sort_order=25
FROM fx_menus alliance_root
WHERE conversion.path='/data/conversions' AND alliance_root.path='/alliance';

DROP TABLE IF EXISTS fx_risk_reviews;
