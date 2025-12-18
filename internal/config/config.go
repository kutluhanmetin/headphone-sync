package config

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	Channels []string `yaml:"channels"`
	Download Download `yaml:"download"`
	Cookies  Cookies  `yaml:"cookies"`
	USB      USB      `yaml:"usb"`
}

// ProcessedChannel represents a processed channel with extracted info
type ProcessedChannel struct {
	Name    string
	URL     string
	FeedURL string
}

// Download represents download settings
type Download struct {
	Directory          string `yaml:"directory"`
	MinDurationSeconds int    `yaml:"min_duration_seconds"`
	AudioFormat        string `yaml:"audio_format"`
	AudioQuality       int    `yaml:"audio_quality"`
	MaxPerChannel      int    `yaml:"max_per_channel"`
}

// Cookies represents browser cookie settings
type Cookies struct {
	Browser string `yaml:"browser"`
}

// USB represents USB device settings
type USB struct {
	DeviceName      string `yaml:"device_name"`
	TargetDirectory string `yaml:"target_directory"`
}

// Load loads the configuration from a YAML file
func Load(configPath string) (*Config, error) {
	// Expand ~ to home directory
	if strings.HasPrefix(configPath, "~/") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		configPath = filepath.Join(homeDir, configPath[2:])
	}

	// Read the config file
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse YAML
	var config Config
	err = yaml.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Validate and set defaults
	err = config.validate()
	if err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	// Expand download directory path
	if strings.HasPrefix(config.Download.Directory, "~/") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		config.Download.Directory = filepath.Join(homeDir, config.Download.Directory[2:])
	}

	return &config, nil
}

// validate validates the configuration and sets defaults
func (c *Config) validate() error {
	// Check if at least one channel is configured
	if len(c.Channels) == 0 {
		return fmt.Errorf("no channels configured")
	}

	// Validate channel URLs
	for i, chURL := range c.Channels {
		if strings.TrimSpace(chURL) == "" {
			return fmt.Errorf("channel %d: empty URL", i)
		}
	}

	// Set default download directory
	if c.Download.Directory == "" {
		c.Download.Directory = "./downloads"
	}

	// Set default audio format
	if c.Download.AudioFormat == "" {
		c.Download.AudioFormat = "mp3"
	}

	// Validate audio format
	validFormats := map[string]bool{
		"mp3":  true,
		"m4a":  true,
		"opus": true,
	}
	if !validFormats[c.Download.AudioFormat] {
		return fmt.Errorf("invalid audio format: %s (must be mp3, m4a, or opus)", c.Download.AudioFormat)
	}

	// Set default min duration if not set
	if c.Download.MinDurationSeconds < 0 {
		return fmt.Errorf("min_duration_seconds cannot be negative")
	}

	// Validate audio quality
	if c.Download.AudioQuality < 0 || c.Download.AudioQuality > 9 {
		return fmt.Errorf("audio_quality must be between 0 (best) and 9 (worst)")
	}

	// Set default browser
	if c.Cookies.Browser == "" {
		c.Cookies.Browser = "safari"
	}

	return nil
}

// ProcessChannels converts channel URLs to ProcessedChannel structs with RSS feed URLs
func (c *Config) ProcessChannels() ([]ProcessedChannel, error) {
	var processed []ProcessedChannel

	for _, chURL := range c.Channels {
		chURL = strings.TrimSpace(chURL)

		// Convert to RSS feed URL
		feedURL, name, err := URLToFeedURL(chURL)
		if err != nil {
			return nil, fmt.Errorf("failed to process channel %s: %w", chURL, err)
		}

		processed = append(processed, ProcessedChannel{
			Name:    name,
			URL:     chURL,
			FeedURL: feedURL,
		})
	}

	return processed, nil
}

// URLToFeedURL converts various YouTube URL formats to RSS feed URLs
func URLToFeedURL(urlStr string) (feedURL string, name string, err error) {
	urlStr = strings.TrimSpace(urlStr)

	// If it's already an RSS feed URL, return it
	if strings.Contains(urlStr, "/feeds/videos.xml") {
		return urlStr, extractNameFromFeedURL(urlStr), nil
	}

	// Extract channel ID if it's in the URL
	channelIDRegex := regexp.MustCompile(`channel_id=([a-zA-Z0-9_-]+)`)
	if match := channelIDRegex.FindStringSubmatch(urlStr); len(match) > 1 {
		channelID := match[1]
		return fmt.Sprintf("https://www.youtube.com/feeds/videos.xml?channel_id=%s", channelID), "", nil
	}

	// Check if URL contains channel ID directly
	if strings.Contains(urlStr, "/channel/") {
		parts := strings.Split(urlStr, "/channel/")
		if len(parts) > 1 {
			channelID := strings.Split(parts[1], "/")[0]
			channelID = strings.Split(channelID, "?")[0]
			return fmt.Sprintf("https://www.youtube.com/feeds/videos.xml?channel_id=%s", channelID), "", nil
		}
	}

	// Handle @username or /c/ format - need to fetch the page to get channel ID
	if strings.Contains(urlStr, "/@") || strings.Contains(urlStr, "/c/") || strings.Contains(urlStr, "/user/") {
		channelID, channelName, err := extractChannelIDFromPage(urlStr)
		if err != nil {
			return "", "", fmt.Errorf("failed to extract channel ID: %w", err)
		}
		return fmt.Sprintf("https://www.youtube.com/feeds/videos.xml?channel_id=%s", channelID), channelName, nil
	}

	return "", "", fmt.Errorf("unrecognized URL format: %s", urlStr)
}

// extractChannelIDFromPage fetches a YouTube channel page and extracts the channel ID
func extractChannelIDFromPage(url string) (string, string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", "", fmt.Errorf("failed to fetch page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("bad status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("failed to read page: %w", err)
	}

	bodyStr := string(body)

	// Try multiple patterns to extract channel ID
	// externalId is most reliable as it identifies the channel being viewed
	patterns := []string{
		`"externalId":"([a-zA-Z0-9_-]+)"`,
		`"browseId":"(UC[a-zA-Z0-9_-]+)"`,
		`"channelId":"([a-zA-Z0-9_-]+)"`,
		`channel_id=([a-zA-Z0-9_-]+)`,
	}

	var channelID string
	for _, pattern := range patterns {
		regex := regexp.MustCompile(pattern)
		match := regex.FindStringSubmatch(bodyStr)
		if len(match) >= 2 {
			channelID = match[1]
			break
		}
	}

	if channelID == "" {
		return "", "", fmt.Errorf("channel ID not found in page")
	}

	// Extract channel name
	namePatterns := []string{
		`"channelName":"([^"]+)"`,
		`"title":"([^"]+)"`,
		`<title>([^<]+)</title>`,
	}

	channelName := ""
	for _, pattern := range namePatterns {
		regex := regexp.MustCompile(pattern)
		match := regex.FindStringSubmatch(bodyStr)
		if len(match) >= 2 {
			channelName = match[1]
			// Clean up title (remove " - YouTube" suffix if present)
			channelName = strings.TrimSuffix(channelName, " - YouTube")
			break
		}
	}

	return channelID, channelName, nil
}

// extractNameFromFeedURL tries to extract a name from an RSS feed URL
func extractNameFromFeedURL(feedURL string) string {
	// Just return empty for now, name will be populated when fetching
	return ""
}
