package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"headphone-sync/internal/config"
	"headphone-sync/internal/state"
	"headphone-sync/internal/usb"
)

// YouTube RSS feed structures
type Feed struct {
	XMLName xml.Name `xml:"feed"`
	Title   string   `xml:"title"`
	Entries []Entry  `xml:"entry"`
}

type Entry struct {
	VideoID   string `xml:"http://www.youtube.com/xml/schemas/2015 videoId"`
	Title     string `xml:"title"`
	Published string `xml:"published"`
	Author    Author `xml:"author"`
}

type Author struct {
	Name string `xml:"name"`
}

func main() {
	// Load configuration
	configPath := "config.yaml"
	if len(os.Args) > 1 {
		configPath = os.Args[1]
	}

	fmt.Printf("Loading configuration from: %s\n", configPath)
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	// Process channel URLs to get RSS feed URLs
	fmt.Printf("Processing %d channel(s)...\n", len(cfg.Channels))
	channels, err := cfg.ProcessChannels()
	if err != nil {
		fmt.Printf("Error processing channels: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Successfully processed %d channel(s)\n\n", len(channels))

	// Load state
	statePath := ".state.yaml"
	fmt.Printf("Loading state from: %s\n\n", statePath)
	st, err := state.Load(statePath)
	if err != nil {
		fmt.Printf("Error loading state: %v\n", err)
		os.Exit(1)
	}

	// If downloads folder is empty, reset state (user likely wants to start fresh)
	if isDownloadsFolderEmpty(cfg.Download.Directory) {
		fmt.Println("Downloads folder is empty - resetting state to start fresh\n")
		st = state.New()
	}

	// Create download directory if it doesn't exist
	err = os.MkdirAll(cfg.Download.Directory, 0755)
	if err != nil {
		fmt.Printf("Error creating download directory: %v\n", err)
		os.Exit(1)
	}

	// Process each channel
	for _, channel := range channels {
		fmt.Printf("========================================\n")
		if channel.Name != "" {
			fmt.Printf("Processing channel: %s\n", channel.Name)
		} else {
			fmt.Printf("Processing channel: %s\n", channel.URL)
		}
		fmt.Printf("Feed URL: %s\n", channel.FeedURL)
		fmt.Printf("========================================\n\n")

		// Fetch RSS feed
		feed, err := fetchRSSFeed(channel.FeedURL)
		if err != nil {
			fmt.Printf("❌ Error fetching RSS feed: %v\n\n", err)
			continue
		}

		videos := feed.Entries
		channelName := feed.Title
		fmt.Printf("Found %d videos in feed\n", len(videos))

		// Check if this is the first run for this channel
		isFirstRun := st.IsFirstRun(channel.FeedURL)
		channelState := st.GetChannelState(channel.FeedURL)

		if isFirstRun {
			fmt.Println("First run for this channel - will download only the latest episode")
		} else {
			fmt.Printf("Last check: %s\n", channelState.LastCheck.Format("2006-01-02 15:04:05"))
			if !channelState.LastVideoDate.IsZero() {
				fmt.Printf("Last video: %s (%s)\n", channelState.LastVideoTitle, channelState.LastVideoDate.Format("2006-01-02"))
			}
		}
		fmt.Println()

		// Filter videos based on state
		var videosToProcess []Entry
		if isFirstRun {
			// First run: find the latest video that meets duration requirements
			videosToProcess = videos // We'll process and find the first eligible one
		} else {
			// Subsequent runs: get videos published after last check
			for _, video := range videos {
				publishTime, err := time.Parse(time.RFC3339, video.Published)
				if err != nil {
					fmt.Printf("Warning: failed to parse publish time for %s: %v\n", video.Title, err)
					continue
				}

				if publishTime.After(channelState.LastVideoDate) {
					videosToProcess = append(videosToProcess, video)
				}
			}
			fmt.Printf("Found %d new videos since last check\n\n", len(videosToProcess))
		}

		// Download videos
		downloadCount := 0
		skipCount := 0
		var latestVideoDate time.Time
		var latestVideoTitle string

		for i, video := range videosToProcess {
			fmt.Printf("[%d/%d] Processing: %s\n", i+1, len(videosToProcess), video.Title)
			fmt.Printf("       Published: %s\n", video.Published)
			fmt.Printf("       Video ID: %s\n", video.VideoID)

			// Parse publish time
			publishTime, err := time.Parse(time.RFC3339, video.Published)
			if err != nil {
				fmt.Printf("       ❌ Error parsing time: %v\n\n", err)
				continue
			}

			// Check video duration before downloading
			duration, err := getVideoDuration(video.VideoID, cfg.Cookies.Browser)
			if err != nil {
				fmt.Printf("       ❌ Error getting duration: %v\n\n", err)
				continue
			}

			fmt.Printf("       Duration: %s\n", formatDuration(duration))

			if duration < cfg.Download.MinDurationSeconds {
				fmt.Printf("       ⏭️  Skipped (too short, minimum is %d seconds)\n\n", cfg.Download.MinDurationSeconds)
				skipCount++
				continue
			}

			err = downloadAudio(video.VideoID, video.Title, channelName, publishTime, cfg)
			if err != nil {
				fmt.Printf("       ❌ Error: %v\n\n", err)
				continue
			}

			fmt.Printf("       ✓ Downloaded successfully\n\n")
			downloadCount++

			// Track the latest video we processed
			if latestVideoDate.IsZero() || publishTime.After(latestVideoDate) {
				latestVideoDate = publishTime
				latestVideoTitle = video.Title
			}

			// For first run, only download one episode
			if isFirstRun {
				fmt.Println("First run complete - downloaded latest episode only")
				break
			}
		}

		// Update state if we processed any videos
		if !latestVideoDate.IsZero() {
			st.UpdateChannelState(channel.FeedURL, latestVideoDate, latestVideoTitle)
			fmt.Printf("Updated state: latest video from %s\n", latestVideoDate.Format("2006-01-02"))
		}

		fmt.Printf("Channel summary: %d downloaded, %d skipped\n\n", downloadCount, skipCount)
	}

	// Save state
	err = st.Save(statePath)
	if err != nil {
		fmt.Printf("Warning: failed to save state: %v\n", err)
	}

	// USB sync
	if cfg.USB.DeviceName != "" {
		fmt.Println("========================================")
		fmt.Println("Checking for USB device...")
		device, err := usb.DetectDevice(cfg.USB.DeviceName)
		if err != nil {
			fmt.Printf("⚠️  USB device not detected: %v\n", err)
			fmt.Printf("Files remain in: %s\n", cfg.Download.Directory)
		} else {
			fmt.Printf("✅ USB device detected: %s\n", device.Name)
			fmt.Printf("Syncing files to: %s/%s\n", device.Path, cfg.USB.TargetDirectory)

			copiedCount, err := usb.SyncFiles(device, cfg.Download.Directory, cfg.USB.TargetDirectory)
			if err != nil {
				fmt.Printf("❌ Error syncing files: %v\n", err)
			} else if copiedCount == 0 {
				fmt.Println("✓ All files already on device (nothing to copy)")
			} else {
				fmt.Printf("✓ Copied %d file(s) to USB device\n", copiedCount)
			}
		}
	}

	fmt.Println("========================================")
	fmt.Println("All done! Check the download directory for MP3 files.")
	fmt.Printf("Download directory: %s\n", cfg.Download.Directory)
}

func fetchRSSFeed(feedURL string) (*Feed, error) {
	// Fetch the RSS feed
	resp, err := http.Get(feedURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch feed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bad status code: %d", resp.StatusCode)
	}

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Parse XML
	var feed Feed
	err = xml.Unmarshal(body, &feed)
	if err != nil {
		return nil, fmt.Errorf("failed to parse XML: %w", err)
	}

	return &feed, nil
}

func downloadAudio(videoID string, videoTitle string, channelName string, publishTime time.Time, cfg *config.Config) error {
	// Check if yt-dlp is installed
	_, err := exec.LookPath("yt-dlp")
	if err != nil {
		return fmt.Errorf("yt-dlp not found. Please install it: https://github.com/yt-dlp/yt-dlp")
	}

	// Construct YouTube URL
	videoURL := fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)

	// Format the filename: YYYYMMDDHHMM - CHANNEL_NAME - VIDEO_NAME.EXTENSION
	datePrefix := publishTime.Format("200601021504") // YYYYMMDDHHMM
	sanitizedChannel := sanitizeFilename(channelName)
	sanitizedTitle := sanitizeFilename(videoTitle)
	filename := fmt.Sprintf("%s - %s - %s.%%(ext)s", datePrefix, sanitizedChannel, sanitizedTitle)
	outputTemplate := filepath.Join(cfg.Download.Directory, filename)

	// Build yt-dlp arguments
	args := []string{
		"-x",
		"--audio-format", cfg.Download.AudioFormat,
		"--audio-quality", fmt.Sprintf("%d", cfg.Download.AudioQuality),
		"--cookies-from-browser", cfg.Cookies.Browser,
		"-o", outputTemplate,
		videoURL,
	}

	// Execute yt-dlp command
	cmd := exec.Command("yt-dlp", args...)

	// Capture output for debugging
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("yt-dlp failed: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// sanitizeFilename removes or replaces characters that are invalid in filenames
func sanitizeFilename(name string) string {
	// Replace invalid characters with underscores
	invalid := []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"}
	result := name
	for _, char := range invalid {
		result = strings.ReplaceAll(result, char, "_")
	}
	return result
}

func getVideoDuration(videoID string, browser string) (int, error) {
	// Construct YouTube URL
	videoURL := fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)

	// Use yt-dlp to get video metadata as JSON without downloading
	cmd := exec.Command("yt-dlp",
		"--dump-json",
		"--cookies-from-browser", browser,
		videoURL,
	)

	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("failed to get video metadata: %w", err)
	}

	// Parse JSON to get duration
	var metadata map[string]interface{}
	err = json.Unmarshal(output, &metadata)
	if err != nil {
		return 0, fmt.Errorf("failed to parse metadata JSON: %w", err)
	}

	// Duration is in seconds
	durationFloat, ok := metadata["duration"].(float64)
	if !ok {
		return 0, fmt.Errorf("duration not found in metadata")
	}

	return int(durationFloat), nil
}

func formatDuration(seconds int) string {
	minutes := seconds / 60
	remainingSeconds := seconds % 60

	if minutes >= 60 {
		hours := minutes / 60
		minutes = minutes % 60
		return fmt.Sprintf("%dh %dm %ds", hours, minutes, remainingSeconds)
	}

	return fmt.Sprintf("%dm %ds", minutes, remainingSeconds)
}

// isDownloadsFolderEmpty checks if the downloads folder is empty or doesn't exist
func isDownloadsFolderEmpty(directory string) bool {
	entries, err := os.ReadDir(directory)
	if err != nil {
		// If directory doesn't exist, consider it empty
		return true
	}

	// Check if there are any non-hidden files
	for _, entry := range entries {
		// Skip hidden files (starting with .)
		if !strings.HasPrefix(entry.Name(), ".") {
			return false
		}
	}

	return true
}
