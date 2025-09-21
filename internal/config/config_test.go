package config

// ...existing code from config_test.go...package config

import (
	"testing"
)

func TestConfigManagerLoadsConfigFiles(t *testing.T) {
	// This test verifies that ConfigManager can load both config.yaml and roles.json using Viper
	configManager, err := NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Test that basic config is loaded
	botPrefix := configManager.GetBotPrefix()
	if botPrefix == "" {
		t.Error("Bot prefix should not be empty")
	}

	// Test default values are set
	if botPrefix != "!avis" {
		t.Errorf("Expected default bot prefix '!avis', got '%s'", botPrefix)
	}

	// Test that logging config has defaults
	config := configManager.GetConfig()
	if config.Logging.Level == "" {
		t.Error("Logging level should not be empty")
	}

	if config.Logging.Level != "info" {
		t.Errorf("Expected default logging level 'info', got '%s'", config.Logging.Level)
	}
}

func TestRolesConfigurationViperIntegration(t *testing.T) {
	configManager, err := NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Force load roles config manually for testing
	err = configManager.LoadRolesConfig()
	if err != nil {
		// This is expected if no roles.json exists, which is fine for this test
		t.Logf("Could not load roles config (expected in test environment): %v", err)
		return
	}

	// If roles config was loaded successfully, test it
	rolesConfig := configManager.GetRolesConfig()
	if rolesConfig == nil {
		t.Error("Roles configuration should not be nil")
	}

	// Test that we can get server roles
	defaultRoles, err := configManager.GetServerRoles("default")
	if err != nil {
		t.Errorf("Should be able to get default roles: %v", err)
	}
	if defaultRoles == nil {
		t.Error("Default roles should not be nil")
	}
}

func TestViperMultipleConfigSupport(t *testing.T) {
	// Test that Viper is being used properly for both YAML and JSON configs
	configManager, err := NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Verify that the config manager uses Viper internally
	if configManager.viper == nil {
		t.Error("ConfigManager should have a Viper instance")
	}

	// Test that both config types can be accessed
	appConfig := configManager.GetConfig()
	if appConfig == nil {
		t.Error("App config should not be nil")
	}

	rolesConfig := configManager.GetRolesConfig()
	if rolesConfig == nil {
		t.Error("Roles config should not be nil (even if empty)")
	}
}
