package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"mikan-sync-115/model"
	"mikan-sync-115/service"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine) {
	api := r.Group("/api")
	{
		// Config
		api.GET("/config", getConfig)
		api.PUT("/config", updateConfig)

		// Subscriptions
		api.GET("/subscriptions", listSubscriptions)
		api.POST("/subscriptions", createSubscription)
		api.PUT("/subscriptions/:id", updateSubscription)
		api.DELETE("/subscriptions/:id", deleteSubscription)

		// Episodes
		api.GET("/subscriptions/:id/episodes", listEpisodes)
		api.POST("/subscriptions/:id/refresh", refreshEpisodes)
		api.POST("/subscriptions/:id/sync", syncEpisodes)
		api.PUT("/episodes/:id/status", updateEpisodeStatus)
	}
}

// --- Config ---

func getConfig(c *gin.Context) {
	cfg, err := model.GetAllConfig()
	if err != nil {
		slog.Error("getConfig failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, cfg)
}

func updateConfig(c *gin.Context) {
	var body map[string]string
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	for k, v := range body {
		if err := model.SetConfig(k, v); err != nil {
			slog.Error("setConfig failed", "key", k, "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	slog.Info("config updated", "keys", len(body))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Subscriptions ---

func listSubscriptions(c *gin.Context) {
	subs, err := model.ListSubs()
	if err != nil {
		slog.Error("listSubscriptions failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, subs)
}

func createSubscription(c *gin.Context) {
	var body struct {
		Name   string `json:"name" binding:"required"`
		RSSURL string `json:"rss_url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	sub, err := model.CreateSub(body.Name, body.RSSURL)
	if err != nil {
		slog.Error("createSubscription failed", "name", body.Name, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	slog.Info("subscription created", "id", sub.ID, "name", sub.Name)
	c.JSON(http.StatusOK, sub)
}

func updateSubscription(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		Name      string  `json:"name" binding:"required"`
		RSSURL    string  `json:"rss_url" binding:"required"`
		Enabled   *bool   `json:"enabled"`
		FolderCID *string `json:"folder_cid"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if err := model.UpdateSub(id, body.Name, body.RSSURL, enabled); err != nil {
		slog.Error("updateSubscription failed", "id", id, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if body.FolderCID != nil {
		if err := model.UpdateSubFolderCID(id, *body.FolderCID); err != nil {
			slog.Error("updateSubscription folder_cid failed", "id", id, "error", err)
		}
	}
	sub, _ := model.GetSub(id)
	slog.Info("subscription updated", "id", id, "name", body.Name, "folder_cid", sub.FolderCID)
	c.JSON(http.StatusOK, sub)
}

func deleteSubscription(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	if err := model.DeleteSub(id); err != nil {
		slog.Error("deleteSubscription failed", "id", id, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	slog.Info("subscription deleted", "id", id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Episodes ---

func listEpisodes(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	eps, err := model.ListEpisodes(id)
	if err != nil {
		slog.Error("listEpisodes failed", "sub_id", id, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, eps)
}

func refreshEpisodes(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	sub, err := model.GetSub(id)
	if err != nil {
		slog.Error("refreshEpisodes: sub not found", "id", id, "error", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription not found"})
		return
	}

	proxy, _ := model.GetConfig("http_proxy")
	parsed, err := service.FetchRSS(sub.RSSURL, proxy)
	if err != nil {
		slog.Error("refreshEpisodes: RSS fetch failed", "sub_id", id, "url", sub.RSSURL, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to fetch RSS: %v", err)})
		return
	}

	var newCount int
	for _, ep := range parsed {
		e, err := model.UpsertEpisode(sub.ID, ep.Title, ep.TorrentHash, ep.PubDate)
		if err != nil {
			slog.Warn("refreshEpisodes: upsert failed", "title", ep.Title, "error", err)
			continue
		}
		if e.Status == "pending" {
			newCount++
		}
	}

	eps, _ := model.ListEpisodes(sub.ID)
	slog.Info("refreshEpisodes done", "sub_id", id, "name", sub.Name, "total_rss", len(parsed), "new", newCount)
	c.JSON(http.StatusOK, gin.H{
		"episodes":  eps,
		"new_count": newCount,
		"total":     len(parsed),
	})
}

func syncEpisodes(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		EpisodeIDs []int64 `json:"episode_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	results := service.SyncEpisodes(id, body.EpisodeIDs)
	c.JSON(http.StatusOK, results)
}

func updateEpisodeStatus(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := model.UpdateEpisodeStatus(id, body.Status, ""); err != nil {
		slog.Error("updateEpisodeStatus failed", "id", id, "status", body.Status, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ep, _ := model.GetEpisode(id)
	slog.Info("episode status updated", "id", id, "status", body.Status)
	c.JSON(http.StatusOK, ep)
}
