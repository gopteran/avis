package channels

import (
	"testing"

	"github.com/gopteran2/avis/internal/config"
)

func TestChannelConfiguration(t *testing.T) {
	// Test loading the channel configuration
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to load channel configuration: %v", err)
	}

	// Test default configuration
	defaultConfig, err := configManager.GetServerConfig("default")
	if err != nil {
		t.Fatalf("Failed to get default configuration: %v", err)
	}

	if len(defaultConfig.Categories) == 0 {
		t.Error("Expected categories in default configuration")
	}

	if len(defaultConfig.StandaloneChannels) == 0 {
		t.Error("Expected standalone channels in default configuration")
	}
}

func TestGamingConfiguration(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to load channel configuration: %v", err)
	}

	// Test gaming configuration
	gamingConfig, err := configManager.GetServerConfig("gaming")
	if err != nil {
		t.Fatalf("Failed to get gaming configuration: %v", err)
	}

	if len(gamingConfig.Categories) == 0 {
		t.Error("Expected categories in gaming configuration")
	}

	// Verify expected categories exist
	expectedCategories := []string{"General", "Gaming"}
	foundCategories := make(map[string]bool)

	for _, category := range gamingConfig.Categories {
		foundCategories[category.Name] = true
	}

	for _, expected := range expectedCategories {
		if !foundCategories[expected] {
			t.Errorf("Expected category '%s' not found in gaming configuration", expected)
		}
	}
}

func TestChannelTypes(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to load channel configuration: %v", err)
	}

	defaultConfig, err := configManager.GetServerConfig("default")
	if err != nil {
		t.Fatalf("Failed to get default configuration: %v", err)
	}

	// Test that we have both text and voice channels
	hasTextChannel := false
	hasVoiceChannel := false

	for _, category := range defaultConfig.Categories {
		for _, channel := range category.Channels {
			switch channel.Type {
			case "text":
				hasTextChannel = true
			case "voice":
				hasVoiceChannel = true
			}
		}
	}

	if !hasTextChannel {
		t.Error("Expected at least one text channel in default configuration")
	}

	if !hasVoiceChannel {
		t.Error("Expected at least one voice channel in default configuration")
	}
}

func TestServerTypes(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to load channel configuration: %v", err)
	}

	// Test all expected server types
	expectedTypes := []string{"default", "gaming"}

	for _, serverType := range expectedTypes {
		_, err := configManager.GetServerConfig(serverType)
		if err != nil {
			t.Errorf("Failed to load '%s' server configuration: %v", serverType, err)
		}
	}

	// Test invalid server type
	_, err = configManager.GetServerConfig("invalid_type")
	if err == nil {
		t.Error("Expected error for invalid server type")
	}
}

func TestChannelTopics(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to load channel configuration: %v", err)
	}

	defaultConfig, err := configManager.GetServerConfig("default")
	if err != nil {
		t.Fatalf("Failed to get default configuration: %v", err)
	}

	// Check that text channels have topics
	for _, category := range defaultConfig.Categories {
		for _, channel := range category.Channels {
			if channel.Type == "text" && channel.Topic == "" {
				t.Logf("Warning: Text channel '%s' has no topic", channel.Name)
			}
		}
	}

	// Check standalone channels have topics
	for _, channel := range defaultConfig.StandaloneChannels {
		if channel.Type == "text" && channel.Topic == "" {
			t.Logf("Warning: Standalone text channel '%s' has no topic", channel.Name)
		}
	}
}
