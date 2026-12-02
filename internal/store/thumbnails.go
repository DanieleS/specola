package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Thumbnails show pages in the gallery (migration 0018). The server makes the
// image (internal/server/thumbnails.go); the store keeps one per version and
// serves the newest among a page's versions up to its current one, so a new
// version shows the previous image until someone takes its own.

// SetThumbnail stores img (a JPEG of width×height the server made) as the
// thumbnail of version of page id, replacing any it had, and returns its
// hash. sub must be able to edit the page; the version must exist and not be
// newer than the current one.
func (s *Store) SetThumbnail(ctx context.Context, sub, id string, version int, img []byte, width, height int) (string, error) {
	if err := checkPage(ctx, s.pool, id, sub, RoleEditor); err != nil {
		return "", err
	}
	sum := sha256.Sum256(img)
	hash := hex.EncodeToString(sum[:8])
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO version_thumbnail (asset_version_id, content, hash, width, height, created_by_sub)
		SELECT av.id, $3, $4, $5, $6, $7
		FROM asset_version av JOIN asset a ON a.id = av.asset_id
		WHERE av.asset_id = $1::uuid AND av.version = $2 AND av.version <= a.current_version
		ON CONFLICT (asset_version_id) DO UPDATE
		SET content = EXCLUDED.content, hash = EXCLUDED.hash, width = EXCLUDED.width,
		    height = EXCLUDED.height, created_by_sub = EXCLUDED.created_by_sub, created_at = now()`,
		id, version, img, hash, width, height, sub)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	return hash, nil
}

// Thumbnail returns the thumbnail the gallery shows for page id and its hash:
// the newest among its versions up to the current one. Anyone who can see the
// page can have it; an archived page's, its owners only, as Archived lists
// it to them alone. ErrNotFound when the page has none.
func (s *Store) Thumbnail(ctx context.Context, sub, id string) (img []byte, hash string, err error) {
	var r Role
	var archived bool
	err = s.pool.QueryRow(ctx, `
		SELECT asset_access($2, a.id, true), a.archived_at IS NOT NULL OR (a.folder_id IS NOT NULL AND folder_hidden(a.folder_id))
		FROM asset a WHERE a.id = $1::uuid AND a.deleted_at IS NULL`, id, sub).Scan(&r, &archived)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidText(err) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if r == RoleNone || (archived && r != RoleOwner) {
		return nil, "", ErrNotFound
	}
	err = s.pool.QueryRow(ctx, `
		SELECT t.content, t.hash
		FROM asset_version av
		JOIN asset a ON a.id = av.asset_id
		JOIN version_thumbnail t ON t.asset_version_id = av.id
		WHERE av.asset_id = $1::uuid AND av.version <= a.current_version
		ORDER BY av.version DESC LIMIT 1`, id).Scan(&img, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return img, hash, err
}
