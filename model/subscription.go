package model

import "time"

type Subscription struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	RSSURL     string    `json:"rss_url"`
	FolderCID  string    `json:"folder_cid"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func CreateSub(name, rssURL string) (*Subscription, error) {
	res, err := DB.Exec(
		"INSERT INTO subscriptions (name, rss_url) VALUES (?, ?)",
		name, rssURL,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetSub(id)
}

func GetSub(id int64) (*Subscription, error) {
	s := &Subscription{}
	var enabled int
	err := DB.QueryRow(
		"SELECT id, name, rss_url, folder_cid, enabled, created_at, updated_at FROM subscriptions WHERE id = ?", id,
	).Scan(&s.ID, &s.Name, &s.RSSURL, &s.FolderCID, &enabled, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.Enabled = enabled == 1
	return s, nil
}

func ListSubs() ([]Subscription, error) {
	rows, err := DB.Query("SELECT id, name, rss_url, folder_cid, enabled, created_at, updated_at FROM subscriptions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var subs []Subscription
	for rows.Next() {
		var s Subscription
		var enabled int
		if err := rows.Scan(&s.ID, &s.Name, &s.RSSURL, &s.FolderCID, &enabled, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.Enabled = enabled == 1
		subs = append(subs, s)
	}
	return subs, nil
}

func UpdateSub(id int64, name, rssURL string, enabled bool) error {
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	_, err := DB.Exec(
		"UPDATE subscriptions SET name=?, rss_url=?, enabled=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
		name, rssURL, enabledInt, id,
	)
	return err
}

func UpdateSubFolderCID(id int64, folderCID string) error {
	_, err := DB.Exec(
		"UPDATE subscriptions SET folder_cid=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
		folderCID, id,
	)
	return err
}

func DeleteSub(id int64) error {
	_, err := DB.Exec("DELETE FROM episodes WHERE sub_id = ?", id)
	if err != nil {
		return err
	}
	_, err = DB.Exec("DELETE FROM subscriptions WHERE id = ?", id)
	return err
}
