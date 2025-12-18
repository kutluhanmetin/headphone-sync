package usb

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// DeviceInfo contains information about a detected USB device
type DeviceInfo struct {
	Name string
	Path string
}

// DetectDevice checks if a USB device is connected based on device name
// Returns the device info if found, or an error if not detected
func DetectDevice(deviceName string) (*DeviceInfo, error) {
	if deviceName == "" {
		return nil, fmt.Errorf("no device name specified in configuration")
	}

	// Check /Volumes/{device_name} (macOS)
	volumePath := filepath.Join("/Volumes", deviceName)
	if exists, err := pathExists(volumePath); err != nil {
		return nil, fmt.Errorf("failed to check device: %w", err)
	} else if exists {
		return &DeviceInfo{
			Name: deviceName,
			Path: volumePath,
		}, nil
	}

	return nil, fmt.Errorf("device '%s' not found in /Volumes", deviceName)
}

// SyncFiles copies files from source directory to USB device's target directory
// Only copies files that don't already exist on the device
func SyncFiles(device *DeviceInfo, sourceDir string, targetDir string) (int, error) {
	// Create full target path on USB device
	targetPath := filepath.Join(device.Path, targetDir)

	// Create target directory if it doesn't exist
	err := os.MkdirAll(targetPath, 0755)
	if err != nil {
		return 0, fmt.Errorf("failed to create target directory: %w", err)
	}

	// Read source directory
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return 0, fmt.Errorf("failed to read source directory: %w", err)
	}

	copiedCount := 0

	// Copy each file that doesn't exist on the device
	for _, entry := range entries {
		if entry.IsDir() {
			continue // Skip directories
		}

		sourcePath := filepath.Join(sourceDir, entry.Name())
		destPath := filepath.Join(targetPath, entry.Name())

		// Check if file already exists on device
		if _, err := os.Stat(destPath); err == nil {
			// File exists, skip
			continue
		}

		// Copy file
		err = copyFile(sourcePath, destPath)
		if err != nil {
			return copiedCount, fmt.Errorf("failed to copy %s: %w", entry.Name(), err)
		}

		copiedCount++
	}

	return copiedCount, nil
}

// pathExists checks if a path exists and is accessible
func pathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// copyFile copies a file from source to destination
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return err
	}

	return destFile.Sync()
}
