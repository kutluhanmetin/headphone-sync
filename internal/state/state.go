package state

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// State represents the application state
type State struct {
	Channels map[string]ChannelState `yaml:"channels"`
}

// ChannelState represents the state for a single channel
type ChannelState struct {
	LastCheck      time.Time `yaml:"last_check"`
	LastVideoDate  time.Time `yaml:"last_video_date"`
	LastVideoTitle string    `yaml:"last_video_title,omitempty"`
}

// New creates a new empty state
func New() *State {
	return &State{
		Channels: make(map[string]ChannelState),
	}
}

// Load loads the state from a file
func Load(statePath string) (*State, error) {
	// If file doesn't exist, return empty state
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		return &State{
			Channels: make(map[string]ChannelState),
		}, nil
	}

	// Read the state file
	data, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	// Parse YAML
	var state State
	err = yaml.Unmarshal(data, &state)
	if err != nil {
		return nil, fmt.Errorf("failed to parse state file: %w", err)
	}

	// Initialize map if nil
	if state.Channels == nil {
		state.Channels = make(map[string]ChannelState)
	}

	return &state, nil
}

// Save saves the state to a file
func (s *State) Save(statePath string) error {
	// Marshal to YAML
	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	// Write to file
	err = os.WriteFile(statePath, data, 0644)
	if err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	return nil
}

// GetChannelState returns the state for a channel, or zero values if not found
func (s *State) GetChannelState(feedURL string) ChannelState {
	if state, ok := s.Channels[feedURL]; ok {
		return state
	}
	return ChannelState{}
}

// UpdateChannelState updates the state for a channel
func (s *State) UpdateChannelState(feedURL string, lastVideoDate time.Time, lastVideoTitle string) {
	s.Channels[feedURL] = ChannelState{
		LastCheck:      time.Now(),
		LastVideoDate:  lastVideoDate,
		LastVideoTitle: lastVideoTitle,
	}
}

// IsFirstRun returns true if this is the first run for a channel
func (s *State) IsFirstRun(feedURL string) bool {
	_, exists := s.Channels[feedURL]
	return !exists
}
