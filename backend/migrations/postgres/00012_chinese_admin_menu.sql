-- +goose Up
UPDATE fx_menus SET name='推广活动' WHERE path='/alliance/offers';
UPDATE fx_menus SET name='渠道回传' WHERE path='/alliance/postbacks';
UPDATE fx_menus SET name='跟踪链接' WHERE path='/distribution/links';
UPDATE fx_menus SET name='智能链接' WHERE path='/distribution/smart-links';
UPDATE fx_menus SET name='分发规则' WHERE path='/distribution/rules';
UPDATE fx_menus SET name='账户管理' WHERE path='/system/users';

-- +goose Down
UPDATE fx_menus SET name='Offer' WHERE path='/alliance/offers';
UPDATE fx_menus SET name='渠道 Postback' WHERE path='/alliance/postbacks';
UPDATE fx_menus SET name='Tracking Link' WHERE path='/distribution/links';
UPDATE fx_menus SET name='SmartLink' WHERE path='/distribution/smart-links';
UPDATE fx_menus SET name='RuleSet' WHERE path='/distribution/rules';
UPDATE fx_menus SET name='用户管理' WHERE path='/system/users';
