package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (s *vedioTaskStore) AssetCleanupTasks(ctx context.Context) ([]*service.VedioTask, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT document FROM vedio_tasks WHERE state IN ('completed','failed') AND jsonb_array_length(COALESCE(NULLIF(document->'Assets','null'::jsonb),'[]'::jsonb))>0 ORDER BY updated_at LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []*service.VedioTask{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var t service.VedioTask
		if err = json.Unmarshal(raw, &t); err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	return tasks, rows.Err()
}

func (s *vedioTaskStore) CompleteAssetCleanup(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE vedio_tasks SET document=jsonb_set(document,'{Assets}','[]'::jsonb) WHERE id=$1 AND state IN ('completed','failed')`, id)
	return err
}

var _ service.VedioMaterialStore = (*vedioTaskStore)(nil)

func (s *vedioTaskStore) ReserveMaterial(ctx context.Context, m *service.VedioMaterial) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE", m.UserID).Scan(&id); err != nil {
		return err
	}
	var count int
	var size int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE created_at>NOW()-INTERVAL '1 day'),COALESCE(sum(size_bytes) FILTER (WHERE state<>'deleted'),0) FROM vedio_materials WHERE user_id=$1`, m.UserID).Scan(&count, &size); err != nil {
		return err
	}
	if count >= 100 || size+m.Size > 500<<20 {
		return service.ErrVedioUploadBusy
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO vedio_materials(id,user_id,api_key_id,group_id,kind,size_bytes,duration_seconds,object_key,expires_at) SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9 WHERE EXISTS (SELECT 1 FROM api_keys WHERE id=$3 AND user_id=$2 AND (group_id=$4 OR EXISTS (SELECT 1 FROM api_key_groups WHERE api_key_id=$3 AND group_id=$4)) AND status='active' AND deleted_at IS NULL AND (expires_at IS NULL OR expires_at>NOW()))`, m.ID, m.UserID, m.APIKeyID, m.GroupID, m.Kind, m.Size, m.Duration, m.ObjectKey, m.Expires)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return service.ErrVedioMaterialUnavailable
	}
	return tx.Commit()
}

func (s *vedioTaskStore) CompleteMaterial(ctx context.Context, m *service.VedioMaterial) error {
	result, err := s.db.ExecContext(ctx, "UPDATE vedio_materials SET url=$1,state='ready',expires_at=$3 WHERE id=$2 AND state='uploading' AND expires_at>NOW()", m.URL, m.ID, m.Expires)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.ErrVedioMaterialUnavailable
	}
	return err
}

func (s *vedioTaskStore) GetMaterial(ctx context.Context, id string, user, key, group int64) (*service.VedioMaterial, error) {
	m := &service.VedioMaterial{}
	err := s.db.QueryRowContext(ctx, `SELECT id,user_id,api_key_id,group_id,kind,size_bytes,duration_seconds,object_key,url,state,expires_at FROM vedio_materials WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND group_id=$4 AND state NOT IN ('deleting','deleted') AND expires_at>NOW()`, id, user, key, group).Scan(&m.ID, &m.UserID, &m.APIKeyID, &m.GroupID, &m.Kind, &m.Size, &m.Duration, &m.ObjectKey, &m.URL, &m.State, &m.Expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrVedioNotFound
	}
	return m, err
}

func (s *vedioTaskStore) DeleteMaterial(ctx context.Context, id string, user, key, group int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Same user lock as task admission prevents deletion racing a new task reference.
	var locked int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", user).Scan(&locked); err != nil {
		return err
	}
	var found string
	err = tx.QueryRowContext(ctx, `SELECT id FROM vedio_materials WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND group_id=$4 AND state NOT IN ('deleting','deleted') AND expires_at>NOW() FOR UPDATE`, id, user, key, group).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrVedioNotFound
	}
	if err != nil {
		return err
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM vedio_tasks WHERE user_id=$1 AND state NOT IN ('completed','failed') AND document->'MaterialIDs' ? $2)`, user, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return service.ErrVedioConflict
	}
	if _, err = tx.ExecContext(ctx, "UPDATE vedio_materials SET state='deleting',expires_at=NOW() WHERE id=$1", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *vedioTaskStore) ExpiredMaterials(ctx context.Context) ([]*service.VedioMaterial, error) {
	// Mark before I/O. Admissions require ready state, so expired objects cannot be reused.
	rows, err := s.db.QueryContext(ctx, `UPDATE vedio_materials m SET state='deleting' WHERE m.id IN (SELECT x.id FROM vedio_materials x WHERE x.state<>'deleted' AND (x.expires_at<=NOW() OR (x.state='uploading' AND x.created_at<NOW()-INTERVAL '1 hour')) AND NOT EXISTS (SELECT 1 FROM vedio_tasks t WHERE t.user_id=x.user_id AND t.state NOT IN ('completed','failed') AND t.document->'MaterialIDs' ? x.id) ORDER BY x.expires_at LIMIT 20 FOR UPDATE SKIP LOCKED) RETURNING m.id,m.object_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []*service.VedioMaterial{}
	for rows.Next() {
		m := &service.VedioMaterial{}
		if err = rows.Scan(&m.ID, &m.ObjectKey); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (s *vedioTaskStore) PurgeMaterial(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE vedio_materials SET state='deleted',url='' WHERE id=$1 AND state='deleting'", id)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM vedio_materials WHERE state='deleted' AND created_at<NOW()-INTERVAL '2 days'")
	return err
}
