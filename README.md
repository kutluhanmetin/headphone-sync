# Headphone Sync

A simple Go application that downloads podcast episodes from YouTube channels and syncs them to your MP3 player.

## Features

- 📺 **RSS-based YouTube downloading** - No API keys required
- 🎵 **High-quality MP3 conversion** - Best audio quality available
- ⏱️ **Duration filtering** - Skip short clips, download full episodes only
- 🔄 **Smart sync** - First run downloads latest episode, subsequent runs download all new content
- 📅 **Chronological filenames** - Files named with date/time for proper sorting
- 💾 **State tracking** - Never download the same episode twice
- 🔌 **Automatic USB sync** - Copies new files to your MP3 player automatically
- 🍪 **Safari cookie authentication** - Uses your Safari login for YouTube access

## How It Works

1. Configure YouTube channels in `config.yaml`
2. Plug in your USB MP3 player
3. Run the program
4. New podcast episodes are downloaded and synced to your device

**Simple workflow:** The program is designed to be run manually whenever you want to sync new episodes. No background services or scheduled tasks.

## Installation

### Prerequisites

1. **Go 1.21 or higher**
   ```bash
   go version
   ```
   Download from: https://golang.org/dl/

2. **yt-dlp** (YouTube downloader)
   ```bash
   # macOS (Homebrew)
   brew install yt-dlp

   # Verify installation
   yt-dlp --version
   ```

3. **ffmpeg** (Audio processing)
   ```bash
   # macOS (Homebrew)
   brew install ffmpeg

   # Verify installation
   ffmpeg -version
   ```

### macOS Permissions (Important!)

The application needs **Full Disk Access** to read Safari cookies for YouTube authentication.

**Setup Steps:**
1. Open **System Settings** → **Privacy & Security** → **Full Disk Access**
2. Click the lock icon and authenticate
3. Click the **+** button
4. Navigate to **Applications** → **Utilities** → **Terminal.app**
5. Add Terminal and enable the checkbox
6. **Restart Terminal** completely (Quit and reopen)

**Why?** YouTube requires authentication to download videos. The app uses your Safari browser cookies to authenticate.

## Configuration

### config.yaml

```yaml
# YouTube channel URLs - paste directly from your browser!
channels:
  - https://www.youtube.com/@ChannelName
  - https://www.youtube.com/@AnotherChannel

# Download settings
download:
  directory: "downloads"
  min_duration_seconds: 300  # Skip videos shorter than 5 minutes
  audio_format: "mp3"
  audio_quality: 0           # 0 = best quality, 9 = worst

# Browser for cookie authentication
cookies:
  browser: "safari"

# USB MP3 player settings
usb:
  device_name: "MP3_PLAYER"  # Your USB device name (see below)
  target_directory: "Podcasts"
```

### Finding Your USB Device Name

When you plug in your USB device, it appears in `/Volumes/`. To find the name:

```bash
ls /Volumes/
```

Example output:
```
Macintosh HD
MY_MP3_PLAYER
```

Use `MY_MP3_PLAYER` as your `device_name` in the config.

### Supported Channel URL Formats

You can paste any of these formats directly:
- `https://www.youtube.com/@ChannelName` ← Recommended (just copy from browser)
- `https://www.youtube.com/c/ChannelName`
- `https://www.youtube.com/channel/UCxxxxx`
- `https://www.youtube.com/feeds/videos.xml?channel_id=UCxxxxx`

The program automatically extracts the RSS feed URL from any format.

## Usage

### Basic Usage

```bash
go run main.go
```

### First Run

On first run for each channel, the program downloads **only the latest episode**. This prevents downloading the entire back catalog.

```
First run for this channel - will download only the latest episode
[1/15] Processing: Latest Episode Title
       Published: 2025-12-17T10:00:00+00:00
       Duration: 45m 30s
       ✓ Downloaded successfully
```

### Subsequent Runs

After the first run, the program downloads **all new episodes** published since the last check:

```
Last check: 2025-12-17 16:00:00
Last video: Previous Episode (2025-12-16)

Found 3 new videos since last check
[1/3] Processing: New Episode 1
       ✓ Downloaded successfully
[2/3] Processing: New Episode 2
       ✓ Downloaded successfully
```

### USB Sync

If a USB device is configured and connected, files are automatically synced:

```
========================================
Checking for USB device...
✅ USB device detected: SWIM PRO
Syncing files to: /Volumes/SWIM PRO/Podcasts
✓ Copied 3 file(s) to USB device
```

If files already exist on the device:
```
✓ All files already on device (nothing to copy)
```

### File Naming

Downloaded files are named for easy sorting:
```
202512171030 - Channel Name - Episode Title.mp3
└── Date/Time  └── Channel   └── Video Title
```

Files automatically sort chronologically when listed alphabetically.

## State Management

The program tracks what's been downloaded in a hidden `.state.yaml` file. This ensures:
- Episodes are never downloaded twice
- Only new content is fetched on subsequent runs

### Resetting State

To start fresh and re-download latest episodes:
```bash
# Delete all downloaded files
rm downloads/*.mp3

# Next run will treat all channels as "first run"
go run main.go
```

When the downloads folder is empty, the state automatically resets.

## Troubleshooting

### "Operation not permitted" when accessing Safari cookies

**Solution:** Grant Full Disk Access to Terminal (see macOS Permissions section above)

### "yt-dlp not found"

**Solution:** Install yt-dlp:
```bash
brew install yt-dlp
```

### "ffmpeg not found" or postprocessing errors

**Solution:** Install ffmpeg:
```bash
brew install ffmpeg
```

### "Sign in to confirm you're not a bot"

**Solutions:**
1. Grant Full Disk Access to Terminal
2. Make sure you're logged into YouTube in Safari
3. Restart Terminal after granting permissions
4. Open the channel in Safari first to ensure cookies are saved

### "channel ID not found in page"

Some channels may have protection or different page structures. Try:
1. Using the direct RSS feed URL format instead
2. Opening the channel page in Safari first
3. Checking if the channel exists and is publicly accessible

### USB device not detected

**Check:**
```bash
ls /Volumes/
```

Make sure:
- Your USB device is plugged in
- The device name in `config.yaml` matches exactly (case-sensitive)
- The device is mounted and accessible

### Videos are skipped as "too short"

The default minimum duration is 300 seconds (5 minutes). This filters out:
- Short promotional clips
- Trailers
- Quick updates

To change the minimum duration, edit `config.yaml`:
```yaml
download:
  min_duration_seconds: 600  # 10 minutes
```

## Tips

### Audio Quality

The default setting (`audio_quality: 0`) downloads the best quality available. This results in:
- Larger file sizes (~50-150MB per hour)
- Best listening experience
- Longer download times

If storage or download speed is a concern, you can reduce quality:
- `0` = Best quality (recommended)
- `3` = Good quality, smaller files
- `5` = Acceptable quality, much smaller files
- `9` = Lowest quality, smallest files

### Managing Downloads

Downloaded files stay in the `downloads/` folder. You can:
- Keep them as a backup
- Delete them after syncing to USB (they won't re-download)
- Move them elsewhere (state tracking is by filename on USB)

### Multiple Channels

You can add as many channels as you want. The program processes them sequentially and tracks state for each channel independently.

## Project Structure

```
headphone-sync/
├── main.go                    # Main application
├── config.yaml                # Your configuration
├── .state.yaml                # State tracking (auto-generated)
├── downloads/                 # Downloaded MP3 files
├── internal/
│   ├── config/               # Configuration management
│   ├── state/                # State tracking
│   └── usb/                  # USB device detection & sync
└── README.md                 # This file
```

## Building

To create a standalone executable:

```bash
go build -o headphone-sync
```

Then run directly:
```bash
./headphone-sync
```

## License

This project is provided as-is for personal use.

## Contributing

This is a personal project. Feedback and suggestions are welcome via issues.