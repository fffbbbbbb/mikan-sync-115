package model

import "time"

type Episode struct {
	ID          int64     `json:"id"`
	SubID       int64     `json:"sub_id"`
	Title       string    `json:"title"`
	TorrentHash string    `json:"torrent_hash"`
	PubDate     string    `json:"pub_date"`
	Status      string    `json:"status"` // pending, downloading, success, failed
	ErrorMsg    string    `json:"error_msg"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func UpsertEpisode(subID int64, title, hash, pubDate string) (*Episode, error) {
	// Try to find existing
	e, err := GetEpisodeByHash(subID, hash)
	if err == nil {
		return e, nil
	}
	// Insert new
	res, err := DB.Exec(
		"INSERT INTO episodes (sub_id, title, torrent_hash, pub_date) VALUES (?, ?, ?, ?)",
		subID, title, hash, pubDate,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetEpisode(id)
}

func GetEpisode(id int64) (*Episode, error) {
	e := &Episode{}
	err := DB.QueryRow(
		"SELECT id, sub_id, title, torrent_hash, pub_date, status, error_msg, created_at, updated_at FROM episodes WHERE id = ?", id,
	).Scan(&e.ID, &e.SubID, &e.Title, &e.TorrentHash, &e.PubDate, &e.Status, &e.ErrorMsg, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return e, nil
}

func GetEpisodeByHash(subID int64, hash string) (*Episode, error) {
	e := &Episode{}
	err := DB.QueryRow(
		"SELECT id, sub_id, title, torrent_hash, pub_date, status, error_msg, created_at, updated_at FROM episodes WHERE sub_id = ? AND torrent_hash = ?",
		subID, hash,
	).Scan(&e.ID, &e.SubID, &e.Title, &e.TorrentHash, &e.PubDate, &e.Status, &e.ErrorMsg, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return e, nil
}

func ListEpisodes(subID int64) ([]Episode, error) {
	rows, err := DB.Query(
		"SELECT id, sub_id, title, torrent_hash, pub_date, status, error_msg, created_at, updated_at FROM episodes WHERE sub_id = ? ORDER BY pub_date DESC",
		subID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var eps []Episode
	for rows.Next() {
		var e Episode
		if err := rows.Scan(&e.ID, &e.SubID, &e.Title, &e.TorrentHash, &e.PubDate, &e.Status, &e.ErrorMsg, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		eps = append(eps, e)
	}
	return eps, nil
}

func UpdateEpisodeStatus(id int64, status, errMsg string) error {
	_, err := DB.Exec(
		"UPDATE episodes SET status=?, error_msg=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
		status, errMsg, id,
	)
	return err
}

func BatchUpdateEpisodeStatus(ids []int64, status, errMsg string) error {
	for _, id := range ids {
		if err := UpdateEpisodeStatus(id, status, errMsg); err != nil {
			return err
		}
	}
	return nil
}
