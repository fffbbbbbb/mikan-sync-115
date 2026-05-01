package service

import (
	"fmt"
	"log/slog"
	"mikan-sync-115/client115"
	"mikan-sync-115/model"
)

type SyncResult struct {
	EpisodeID int64  `json:"episode_id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

func SyncEpisodes(subID int64, episodeIDs []int64) []SyncResult {
	slog.Info("sync started", "sub_id", subID, "episode_count", len(episodeIDs))

	cookie, _ := model.GetConfig("cookie_115")
	rootCID, _ := model.GetConfig("root_folder_cid")
	if rootCID == "" {
		rootCID = "0"
	}

	if cookie == "" {
		slog.Error("sync aborted: cookie_115 not configured")
		return []SyncResult{{Status: "failed", Error: "cookie_115 not configured"}}
	}
	slog.Debug("sync config", "root_cid", rootCID, "cookie_len", len(cookie))

	sub, err := model.GetSub(subID)
	if err != nil {
		slog.Error("sync: subscription not found", "sub_id", subID, "error", err)
		return []SyncResult{{Status: "failed", Error: fmt.Sprintf("subscription not found: %v", err)}}
	}
	slog.Info("sync: subscription loaded", "sub_id", subID, "name", sub.Name, "folder_cid", sub.FolderCID)

	client := client115.NewClient(cookie)

	// Ensure anime directory exists
	folderCID := sub.FolderCID
	if folderCID == "" {
		slog.Info("sync: folder_cid is empty, ensuring dir", "root", rootCID, "name", sub.Name)
		folderCID, err = client.EnsureDir(rootCID, sub.Name)
		if err != nil {
			slog.Error("sync: failed to ensure dir", "root", rootCID, "name", sub.Name, "error", err)
			return []SyncResult{{Status: "failed", Error: fmt.Sprintf("failed to create/find directory: %v", err)}}
		}
		if err := model.UpdateSubFolderCID(subID, folderCID); err != nil {
			slog.Error("sync: failed to save folder_cid", "sub_id", subID, "cid", folderCID, "error", err)
			return []SyncResult{{Status: "failed", Error: fmt.Sprintf("failed to save folder CID: %v", err)}}
		}
		slog.Info("sync: folder_cid resolved", "name", sub.Name, "cid", folderCID)
	}

	var results []SyncResult
	for _, epID := range episodeIDs {
		ep, err := model.GetEpisode(epID)
		if err != nil {
			slog.Error("sync: episode not found", "ep_id", epID, "error", err)
			results = append(results, SyncResult{
				EpisodeID: epID,
				Status:    "failed",
				Error:     fmt.Sprintf("episode not found: %v", err),
			})
			continue
		}

		if ep.Status == "success" {
			slog.Debug("sync: episode already synced, skipping", "ep_id", epID, "title", ep.Title)
			results = append(results, SyncResult{
				EpisodeID: ep.ID,
				Title:     ep.Title,
				Status:    "success",
			})
			continue
		}

		magnet := BuildMagnet(ep.TorrentHash)
		slog.Info("sync: submitting offline task", "ep_id", epID, "title", ep.Title, "hash", ep.TorrentHash, "folder_cid", folderCID)

		if err := client.AddOfflineTask(magnet, folderCID); err != nil {
			model.UpdateEpisodeStatus(ep.ID, "failed", err.Error())
			slog.Error("sync: offline task failed", "ep_id", epID, "title", ep.Title, "error", err)
			results = append(results, SyncResult{
				EpisodeID: ep.ID,
				Title:     ep.Title,
				Status:    "failed",
				Error:     err.Error(),
			})
			continue
		}

		model.UpdateEpisodeStatus(ep.ID, "success", "")
		slog.Info("sync: offline task submitted", "ep_id", epID, "title", ep.Title)
		results = append(results, SyncResult{
			EpisodeID: ep.ID,
			Title:     ep.Title,
			Status:    "success",
		})
	}

	slog.Info("sync completed", "sub_id", subID, "total", len(results))
	return results
}
