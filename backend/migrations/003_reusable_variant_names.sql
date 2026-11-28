ALTER TABLE menu_item_variants DROP CONSTRAINT IF EXISTS menu_item_variants_menu_item_id_name_key_key;
CREATE UNIQUE INDEX IF NOT EXISTS menu_item_variants_active_name_idx ON menu_item_variants(menu_item_id, name_key) WHERE is_active;
