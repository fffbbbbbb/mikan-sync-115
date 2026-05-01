package service

import (
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type RSSFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Channel RSSChannel `xml:"channel"`
}

type RSSChannel struct {
	Title string    `xml:"title"`
	Items []RSSItem `xml:"item"`
}

type RSSItem struct {
	Title     string `xml:"title"`
	Link      string `xml:"link"`
	GUID      string `xml:"guid"`
	Enclosure struct {
		URL    string `xml:"url,attr"`
		Length int64  `xml:"length,attr"`
	} `xml:"enclosure"`
	PubDate string `xml:"pubDate"`
	Torrent struct {
		PubDate string `xml:"pubDate"`
	} `xml:"torrent"`
}

type ParsedEpisode struct {
	Title       string
	TorrentHash string
	PubDate     string
}

var hashRegex = regexp.MustCompile(`[0-9a-fA-F]{40}`)

func FetchRSS(rssURL, proxyAddr string) ([]ParsedEpisode, error) {
	slog.Info("fetching RSS", "url", rssURL, "proxy", proxyAddr)

	client := &http.Client{}
	if proxyAddr != "" {
		proxyURL, err := url.Parse(proxyAddr)
		if err != nil {
			slog.Error("invalid proxy address", "proxy", proxyAddr, "error", err)
			return nil, fmt.Errorf("invalid proxy address: %w", err)
		}
		client.Transport = &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}
	}

	resp, err := client.Get(rssURL)
	if err != nil {
		slog.Error("RSS fetch failed", "url", rssURL, "error", err)
		return nil, fmt.Errorf("failed to fetch RSS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("RSS non-200 status", "url", rssURL, "status", resp.StatusCode)
		return nil, fmt.Errorf("RSS request returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		slog.Error("RSS read body failed", "url", rssURL, "error", err)
		return nil, fmt.Errorf("failed to read RSS body: %w", err)
	}

	slog.Debug("RSS body received", "url", rssURL, "bytes", len(body))

	episodes, err := ParseRSS(body)
	if err != nil {
		slog.Error("RSS parse failed", "url", rssURL, "error", err)
		return nil, err
	}

	slog.Info("RSS parsed", "url", rssURL, "episodes", len(episodes))
	return episodes, nil
}

func ParseRSS(data []byte) ([]ParsedEpisode, error) {
	var feed RSSFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("failed to parse RSS XML: %w", err)
	}

	var episodes []ParsedEpisode
	for _, item := range feed.Channel.Items {
		hash := extractHash(item)
		if hash == "" {
			slog.Warn("RSS item has no extractable hash, skipping", "title", item.Title)
			continue
		}

		pubDate := item.Torrent.PubDate
		if pubDate == "" {
			pubDate = item.PubDate
		}

		episodes = append(episodes, ParsedEpisode{
			Title:       item.Title,
			TorrentHash: strings.ToLower(hash),
			PubDate:     pubDate,
		})
	}
	return episodes, nil
}

func extractHash(item RSSItem) string {
	// Try to extract from enclosure URL first
	if item.Enclosure.URL != "" {
		if m := hashRegex.FindString(item.Enclosure.URL); m != "" {
			return m
		}
	}
	// Try from link
	if item.Link != "" {
		if m := hashRegex.FindString(item.Link); m != "" {
			return m
		}
	}
	// Try from GUID
	if m := hashRegex.FindString(item.GUID); m != "" {
		return m
	}
	return ""
}
