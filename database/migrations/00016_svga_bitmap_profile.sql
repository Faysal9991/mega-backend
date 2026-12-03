-- +goose Up
-- +goose StatementBegin
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_declared_type_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_declared_type_check CHECK(declared_type IN('image/png','image/jpeg','image/gif','application/x-svga'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_format_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_format_check CHECK(format IN('png','gif','svga'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_frame_count_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_frame_count_check CHECK(frame_count BETWEEN 1 AND 300);
ALTER TABLE app.delivery_assets
 ADD COLUMN processing_profile text NOT NULL DEFAULT 'legacy-raster-v1' CHECK(processing_profile IN('legacy-raster-v1','image-v1','package-raster-v1','svga-2x-bitmap-v1')),
 ADD COLUMN fps integer NOT NULL DEFAULT 0 CHECK(fps BETWEEN 0 AND 30),
 ADD COLUMN embedded_images integer NOT NULL DEFAULT 0 CHECK(embedded_images BETWEEN 0 AND 120),
 ADD COLUMN decoded_pixels bigint NOT NULL DEFAULT 0 CHECK(decoded_pixels BETWEEN 0 AND 8000000),
 ADD COLUMN overlay_eligible boolean NOT NULL DEFAULT false;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_svga_profile CHECK(format<>'svga' OR processing_profile='svga-2x-bitmap-v1' AND fps>0 AND embedded_images BETWEEN 1 AND 32 AND decoded_pixels>0);
DO $$ DECLARE r text:=current_database()||'_app'; BEGIN
 EXECUTE format('GRANT UPDATE(processing_profile,fps,embedded_images,decoded_pixels,overlay_eligible) ON app.delivery_assets TO %I',r);
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM app.delivery_assets WHERE format='svga' OR declared_type='application/x-svga' OR frame_count>120) THEN RAISE EXCEPTION 'SVGA rollback requires reviewed retained-data recovery';END IF;
END $$;
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_svga_profile;
ALTER TABLE app.delivery_assets DROP COLUMN processing_profile,DROP COLUMN fps,DROP COLUMN embedded_images,DROP COLUMN decoded_pixels,DROP COLUMN overlay_eligible;
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_frame_count_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_frame_count_check CHECK(frame_count BETWEEN 1 AND 120);
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_format_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_format_check CHECK(format IN('png','gif'));
ALTER TABLE app.delivery_assets DROP CONSTRAINT delivery_assets_declared_type_check;
ALTER TABLE app.delivery_assets ADD CONSTRAINT delivery_assets_declared_type_check CHECK(declared_type IN('image/png','image/jpeg','image/gif'));
-- +goose StatementEnd
