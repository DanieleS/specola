package store

import (
	"context"
)

// What the gallery shows about each item beside its name: who else can see
// it, whether a public link shows it, whose it is when it isn't the caller's,
// and its thumbnail. Worked out for a whole listing at once.

// maxPeopleNames bounds the names an item lists of the people who can see it;
// People still counts them all.
const maxPeopleNames = 3

// displayName is the SQL for how a user is named in the UI: their name, else
// the part of their email before the @, else their sub. u is app_user, which
// may be missing (LEFT JOIN), and sub the column naming them.
func displayName(u, sub string) string {
	return `COALESCE(NULLIF(` + u + `.name, ''), NULLIF(split_part(` + u + `.email, '@', 1), ''), ` + sub + `)`
}

// markExtras fills in People, PeopleNames, Public, LinkViews, Owner and Thumb
// on items as sub sees them. Who an item is shared with, and its public
// links, are told to its owners only, as the share dialog is.
func markExtras(ctx context.Context, q querier, sub string, items []TreeItem) error {
	var ownFolders, ownPages, otherFolders, otherPages, pages []string
	for _, it := range items {
		own := it.Role == "owner"
		switch {
		case it.Kind == "folder" && own:
			ownFolders = append(ownFolders, it.ID)
		case it.Kind == "folder":
			otherFolders = append(otherFolders, it.ID)
		case own:
			ownPages = append(ownPages, it.ID)
		default:
			otherPages = append(otherPages, it.ID)
		}
		if it.Kind == "page" {
			pages = append(pages, it.ID)
		}
	}
	people, err := sharedWith(ctx, q, sub, ownFolders, ownPages)
	if err != nil {
		return err
	}
	links, err := linkSummary(ctx, q, ownPages)
	if err != nil {
		return err
	}
	owners, err := ownerNames(ctx, q, otherFolders, otherPages)
	if err != nil {
		return err
	}
	thumbs, err := thumbHashes(ctx, q, pages)
	if err != nil {
		return err
	}
	for i := range items {
		it := &items[i]
		key := it.Kind + ":" + it.ID
		if p, ok := people[key]; ok {
			it.People = len(p)
			it.PeopleNames = p[:min(len(p), maxPeopleNames)]
		}
		if l, ok := links[it.ID]; ok && it.Kind == "page" {
			it.Public, it.LinkViews = true, l
		}
		it.Owner = owners[key]
		if it.Kind == "page" {
			it.Thumb = thumbs[it.ID]
		}
	}
	return nil
}

// sharedWith maps "kind:id" to the names of everyone the item is shared with,
// directly or through a folder above it, nearest share first. sub (who owns
// the items) is left out.
func sharedWith(ctx context.Context, q querier, sub string, folders, pages []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(folders)+len(pages) == 0 {
		return out, nil
	}
	if folders == nil {
		folders = []string{}
	}
	if pages == nil {
		pages = []string{}
	}
	rows, err := q.Query(ctx, `
		WITH RECURSIVE start AS (
		  SELECT 'folder' AS kind, f.id AS item, f.id AS folder, NULL::uuid AS asset FROM folder f WHERE f.id = ANY($1::uuid[])
		  UNION ALL
		  SELECT 'page', a.id, a.folder_id, a.id FROM asset a WHERE a.id = ANY($2::uuid[])
		), chain AS (
		  SELECT kind, item, folder, 0 AS depth FROM start WHERE folder IS NOT NULL
		  UNION ALL
		  SELECT c.kind, c.item, f.parent_id, c.depth + 1
		  FROM chain c JOIN folder f ON f.id = c.folder
		  WHERE f.parent_id IS NOT NULL AND c.depth < 64
		), grants AS (
		  SELECT s.kind, s.item, e.subject_sub, -1 AS depth, e.created_at
		  FROM start s JOIN acl_entry e ON e.asset_id = s.asset
		  UNION ALL
		  SELECT c.kind, c.item, e.subject_sub, c.depth, e.created_at
		  FROM chain c JOIN acl_entry e ON e.folder_id = c.folder
		), nearest AS (
		  SELECT DISTINCT ON (kind, item, subject_sub) kind, item, subject_sub, depth, created_at
		  FROM grants WHERE subject_sub <> $3
		  ORDER BY kind, item, subject_sub, depth
		)
		SELECT n.kind || ':' || n.item::text, `+displayName("u", "n.subject_sub")+`
		FROM nearest n LEFT JOIN app_user u ON u.sub = n.subject_sub
		ORDER BY n.kind, n.item, n.depth, n.created_at`, folders, pages, sub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, name string
		if err := rows.Scan(&key, &name); err != nil {
			return nil, err
		}
		out[key] = append(out[key], name)
	}
	return out, rows.Err()
}

// linkSummary maps each page that has a working public link to the views of
// its working links.
func linkSummary(ctx context.Context, q querier, pages []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(pages) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT asset_id::text, COALESCE(SUM(views), 0)::bigint
		FROM public_link
		WHERE asset_id = ANY($1::uuid[]) AND (expires_at IS NULL OR expires_at > now())
		GROUP BY asset_id`, pages)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var views int64
		if err := rows.Scan(&id, &views); err != nil {
			return nil, err
		}
		out[id] = views
	}
	return out, rows.Err()
}

// ownerNames maps "kind:id" to the name of whoever made each item.
func ownerNames(ctx context.Context, q querier, folders, pages []string) (map[string]string, error) {
	out := map[string]string{}
	if len(folders)+len(pages) == 0 {
		return out, nil
	}
	if folders == nil {
		folders = []string{}
	}
	if pages == nil {
		pages = []string{}
	}
	rows, err := q.Query(ctx, `
		SELECT 'folder:' || f.id::text, `+displayName("u", "f.created_by_sub")+`
		FROM folder f LEFT JOIN app_user u ON u.sub = f.created_by_sub WHERE f.id = ANY($1::uuid[])
		UNION ALL
		SELECT 'page:' || a.id::text, `+displayName("u", "a.created_by_sub")+`
		FROM asset a LEFT JOIN app_user u ON u.sub = a.created_by_sub WHERE a.id = ANY($2::uuid[])`, folders, pages)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, name string
		if err := rows.Scan(&key, &name); err != nil {
			return nil, err
		}
		out[key] = name
	}
	return out, rows.Err()
}

// thumbHashes maps each page that has a thumbnail to the hash of the one the
// gallery shows: the newest among its versions up to the current one.
func thumbHashes(ctx context.Context, q querier, pages []string) (map[string]string, error) {
	out := map[string]string{}
	if len(pages) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (av.asset_id) av.asset_id::text, t.hash
		FROM asset_version av
		JOIN asset a ON a.id = av.asset_id
		JOIN version_thumbnail t ON t.asset_version_id = av.id
		WHERE av.asset_id = ANY($1::uuid[]) AND av.version <= a.current_version
		ORDER BY av.asset_id, av.version DESC`, pages)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, hash string
		if err := rows.Scan(&id, &hash); err != nil {
			return nil, err
		}
		out[id] = hash
	}
	return out, rows.Err()
}

// InheritedShare is a share on a folder above an item: the person sees the
// item through it, and is managed from that folder.
type InheritedShare struct {
	Share
	FolderID   string `json:"folderId"`
	FolderName string `json:"folderName"`
}

// InheritedShares lists who sees an item through a folder above it, nearest
// folder first, each person once (the nearest share decides their role). sub
// must own the item.
func (s *Store) InheritedShares(ctx context.Context, sub string, kind ItemKind, id string) ([]InheritedShare, error) {
	if err := s.needOwner(ctx, sub, kind, id); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE chain AS (
		  SELECT f.id, f.parent_id, f.name, 0 AS depth FROM folder f
		  WHERE f.id = (SELECT `+kind.parentColumn()+` FROM `+kind.table()+` WHERE id = $1::uuid)
		  UNION ALL
		  SELECT f.id, f.parent_id, f.name, c.depth + 1
		  FROM folder f JOIN chain c ON f.id = c.parent_id
		  WHERE c.depth < 64
		), nearest AS (
		  SELECT DISTINCT ON (e.subject_sub) e.subject_sub, e.role, e.created_at, c.id, c.name, c.depth
		  FROM chain c JOIN acl_entry e ON e.folder_id = c.id
		  WHERE e.subject_sub <> $2
		  ORDER BY e.subject_sub, c.depth
		)
		SELECT n.subject_sub, COALESCE(u.email, ''), COALESCE(u.name, ''),
		       CASE n.role WHEN 'EDITOR' THEN 2 ELSE 1 END, n.created_at,
		       -- Who sees the item is its owner's to know; a folder above
		       -- it that the owner can't see stays unnamed.
		       CASE WHEN folder_access($2, n.id) > 0 THEN n.id::text ELSE '' END,
		       CASE WHEN folder_access($2, n.id) > 0 THEN n.name ELSE '…' END
		FROM nearest n LEFT JOIN app_user u ON u.sub = n.subject_sub
		ORDER BY n.depth, n.created_at`, id, sub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InheritedShare{}
	for rows.Next() {
		var sh InheritedShare
		var r Role
		if err := rows.Scan(&sh.Sub, &sh.Email, &sh.Name, &r, &sh.CreatedAt, &sh.FolderID, &sh.FolderName); err != nil {
			return nil, err
		}
		sh.Role = r.String()
		out = append(out, sh)
	}
	return out, rows.Err()
}
