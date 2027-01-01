package storage

import (
	"context"
	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func (s *Store) WatchSettings(ctx context.Context) (domain.WatchSettings, error) {
	var p domain.WatchSettings
	err := s.db.QueryRowContext(ctx, "SELECT folder,enabled,interval_seconds FROM folder_watch WHERE id=1").Scan(&p.Folder, &p.Enabled, &p.IntervalSeconds)
	return p, err
}
func (s *Store) SaveWatchSettings(ctx context.Context, p domain.WatchSettings) error {
	_, err := s.db.ExecContext(ctx, "UPDATE folder_watch SET folder=?,enabled=?,interval_seconds=? WHERE id=1", p.Folder, p.Enabled, p.IntervalSeconds)
	return err
}
func (s *Store) ImportWatchedDocument(ctx context.Context, name string, data []byte) (int64, bool, error) {
	return s.importDocument(ctx, name, data, true)
}

// A crash between import and PDF.js recognition leaves the durable queue intact.
// Confirmed, archived or previously processed documents are never reprocessed.
func (s *Store) PendingWatched(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id FROM folder_seen f JOIN documents d ON d.id=f.document_id
  WHERE d.active=1 AND d.confirmed=0 AND d.manual_link=0 AND d.recognition_status='pending'
  ORDER BY d.id LIMIT 8`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if e := rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
