package main

import (
	"os"
	"strings"
	"testing"
)

func TestEnvironmentVariableConfig(t *testing.T) {
	// Test environment variable override
	oldToken := os.Getenv("AVIS_BOT_TOKEN")
	oldPrefix := os.Getenv("AVIS_BOT_PREFIX")
	oldDebug := os.Getenv("AVIS_BOT_DEBUG")

	// Set test environment variables
	os.Setenv("AVIS_BOT_TOKEN", "test_token_12345")
	os.Setenv("AVIS_BOT_PREFIX", "!test")
	os.Setenv("AVIS_BOT_DEBUG", "true")

	defer func() {
		// Restore original values
		if oldToken == "" {
			os.Unsetenv("AVIS_BOT_TOKEN")
		} else {
			os.Setenv("AVIS_BOT_TOKEN", oldToken)
		}
		if oldPrefix == "" {
			os.Unsetenv("AVIS_BOT_PREFIX")
		} else {
			os.Setenv("AVIS_BOT_PREFIX", oldPrefix)
		}
		if oldDebug == "" {
			os.Unsetenv("AVIS_BOT_DEBUG")
		} else {
			os.Setenv("AVIS_BOT_DEBUG", oldDebug)
		}
	}()

	// Create config manager
	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	config := configManager.GetConfig()

	// Test that environment variables override config values
	if config.Bot.Token != "test_token_12345" {
		t.Errorf("Expected token 'test_token_12345', got '%s'", config.Bot.Token)
	}

	if config.Bot.Prefix != "!test" {
		t.Errorf("Expected prefix '!test', got '%s'", config.Bot.Prefix)
	}

	if !config.Bot.Debug {
		t.Error("Expected debug to be true")
	}
}

func TestConfigDefaults(t *testing.T) {
	// Clear environment variables to test defaults
	oldToken := os.Getenv("AVIS_BOT_TOKEN")
	os.Setenv("AVIS_BOT_TOKEN", "required_token") // Required field

	defer func() {
		if oldToken == "" {
			os.Unsetenv("AVIS_BOT_TOKEN")
		} else {
			os.Setenv("AVIS_BOT_TOKEN", oldToken)
		}
	}()

	// Unset optional env vars to test defaults
	envVars := []string{"AVIS_BOT_PREFIX", "AVIS_BOT_DEBUG", "AVIS_LOGGING_LEVEL", "AVIS_LOGGING_FORMAT"}
	oldValues := make(map[string]string)

	for _, envVar := range envVars {
		oldValues[envVar] = os.Getenv(envVar)
		os.Unsetenv(envVar)
	}

	defer func() {
		for _, envVar := range envVars {
			if oldValues[envVar] == "" {
				os.Unsetenv(envVar)
			} else {
				os.Setenv(envVar, oldValues[envVar])
			}
		}
	}()

	// Create config manager
	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	config := configManager.GetConfig()

	// Test default values
	if config.Bot.Prefix != "!avis" {
		t.Errorf("Expected default prefix '!avis', got '%s'", config.Bot.Prefix)
	}

	if config.Bot.Debug {
		t.Error("Expected default debug to be false")
	}

	if config.Bot.MaxRetries != 3 {
		t.Errorf("Expected default max_retries 3, got %d", config.Bot.MaxRetries)
	}

	if config.Logging.Level != "info" {
		t.Errorf("Expected default logging level 'info', got '%s'", config.Logging.Level)
	}

	if config.Logging.Format != "text" {
		t.Errorf("Expected default logging format 'text', got '%s'", config.Logging.Format)
	}
}

func TestConfigValidation(t *testing.T) {
	// Test validation with proper config setup
	// Since the main config.yaml has environment variable placeholders,
	// we'll test validation by creating a minimal config manager

	// Test invalid logging level
	oldToken := os.Getenv("AVIS_BOT_TOKEN")
	oldLevel := os.Getenv("AVIS_LOGGING_LEVEL")

	os.Setenv("AVIS_BOT_TOKEN", "test_token")
	os.Setenv("AVIS_LOGGING_LEVEL", "invalid_level")

	defer func() {
		if oldToken == "" {
			os.Unsetenv("AVIS_BOT_TOKEN")
		} else {
			os.Setenv("AVIS_BOT_TOKEN", oldToken)
		}
		if oldLevel == "" {
			os.Unsetenv("AVIS_LOGGING_LEVEL")
		} else {
			os.Setenv("AVIS_LOGGING_LEVEL", oldLevel)
		}
	}()

	_, err := NewConfigManager("channels.json")
	if err == nil {
		t.Error("Expected error for invalid logging level")
	}

	if !strings.Contains(err.Error(), "invalid logging level") {
		t.Errorf("Expected 'invalid logging level' error, got: %v", err)
	}
}

// Note: We skip testing missing token validation because the current YAML config
// has environment variable placeholders that make it complex to test in isolation.
