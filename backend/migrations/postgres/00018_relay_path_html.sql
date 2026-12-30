-- +goose Up
ALTER TABLE fx_promo_links DROP CONSTRAINT IF EXISTS fx_promo_links_path_mode_check;
ALTER TABLE fx_promo_links ADD CONSTRAINT fx_promo_links_path_mode_check CHECK (path_mode IN ('prefix','custom','html'));
ALTER TABLE fx_exports DROP CONSTRAINT IF EXISTS fx_exports_export_type_check;
ALTER TABLE fx_exports ADD CONSTRAINT fx_exports_export_type_check CHECK (export_type IN ('clicks','conversions','visits'));

-- +goose Down
ALTER TABLE fx_promo_links DROP CONSTRAINT IF EXISTS fx_promo_links_path_mode_check;
ALTER TABLE fx_promo_links ADD CONSTRAINT fx_promo_links_path_mode_check CHECK (path_mode IN ('prefix','custom'));
ALTER TABLE fx_exports DROP CONSTRAINT IF EXISTS fx_exports_export_type_check;
ALTER TABLE fx_exports ADD CONSTRAINT fx_exports_export_type_check CHECK (export_type IN ('clicks','conversions'));
