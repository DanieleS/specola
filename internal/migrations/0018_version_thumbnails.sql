-- Thumbnails of page versions, for the gallery. A thumbnail is an image of
-- the page as it first renders, taken in the browser of an owner or editor
-- who opens the version (the page SDK draws its own document; see
-- internal/server/thumbnails.go), and re-encoded by the server as a JPEG of
-- at most 640×400. One per version; taking it again replaces it. hash names
-- the content, so the gallery can cache it for good.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE version_thumbnail (
  asset_version_id uuid        PRIMARY KEY REFERENCES asset_version (id) ON DELETE CASCADE,
  content          bytea       NOT NULL,
  hash             text        NOT NULL,
  width            int         NOT NULL,
  height           int         NOT NULL,
  created_by_sub   text        NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS version_thumbnail;
-- +goose StatementEnd
