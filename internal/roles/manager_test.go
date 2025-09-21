package roles

import (
	"testing"

	"github.com/gopteran2/avis/internal/config"
)

func TestDevTeamsConfiguration(t *testing.T) {
	// Test loading using the new Viper-based configuration
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Try to load roles config - this will look for configs/roles.json in the project root
	err = configManager.LoadRolesConfig()
	if err != nil {
		t.Skipf("Skipping test - roles.json not found: %v", err)
	}
	err = configManager.LoadRolesConfig()
	if err != nil {
		t.Skipf("Skipping test because roles config is not available: %v", err)
	}

	// Test getting dev_teams configuration through the new config manager
	roleGroup, err := configManager.GetServerRoles("dev_teams")
	if err != nil {
		t.Fatalf("Failed to get dev_teams configuration: %v", err)
	}

	if roleGroup == nil {
		t.Fatal("dev_teams configuration is nil")
	}

	// Test that we have the expected admin roles
	if len(roleGroup.AdminRoles) == 0 {
		t.Error("Expected admin roles in dev_teams configuration")
	}

	// Test that we have the expected member roles
	if len(roleGroup.MemberRoles) == 0 {
		t.Error("Expected member roles in dev_teams configuration")
	}

	t.Logf("Successfully loaded dev_teams configuration with %d admin roles and %d member roles",
		len(roleGroup.AdminRoles), len(roleGroup.MemberRoles))
}

func TestGitHubTeamRoles(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Try to load roles config
	err = configManager.LoadRolesConfig()
	if err != nil {
		t.Skipf("Skipping test - roles.json not found: %v", err)
	}

	roleGroup, err := configManager.GetServerRoles("dev_teams")
	if err != nil {
		t.Fatalf("Failed to get dev_teams configuration: %v", err)
	}

	// Expected team names from the actual dev_teams configuration
	expectedTeams := []string{
		// Admin roles (leadership)
		"Pathfinders",
		// Staff roles (security + qa)
		"Gryphons", "Sentinels", "Ravens",
		// Member roles (backend + frontend + dev + infrastructure + documentation)
		"Keelers", "Zephyrs", "Prowlers", "Chatterers", "Harriers", "Archivists",
	}

	// Count total roles (admin + staff + member)
	totalRoles := len(roleGroup.AdminRoles) + len(roleGroup.StaffRoles) + len(roleGroup.MemberRoles)

	if totalRoles != len(expectedTeams) {
		t.Errorf("Expected %d roles, got %d", len(expectedTeams), totalRoles)
	}

	// Check if specific roles exist
	allRoles := append(roleGroup.AdminRoles, roleGroup.StaffRoles...)
	allRoles = append(allRoles, roleGroup.MemberRoles...)
	roleNames := make(map[string]bool)
	for _, role := range allRoles {
		roleNames[role.Name] = true
	}

	for _, expectedTeam := range expectedTeams {
		if !roleNames[expectedTeam] {
			t.Errorf("Expected team role '%s' not found", expectedTeam)
		}
	}
}

func TestRolePermissions(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Try to load roles config
	err = configManager.LoadRolesConfig()
	if err != nil {
		t.Skipf("Skipping test - roles.json not found: %v", err)
	}

	roleGroup, err := configManager.GetServerRoles("dev_teams")
	if err != nil {
		t.Fatalf("Failed to get dev_teams configuration: %v", err)
	}

	// Test that Pathfinders have admin permissions (leadership team)
	foundLeader := false
	for _, role := range roleGroup.AdminRoles {
		if role.Name == "Pathfinders" {
			foundLeader = true
			// Check that pathfinders have elevated permissions
			hasElevated := false
			for _, perm := range role.Permissions {
				if perm == "MANAGE_MESSAGES" || perm == "MANAGE_CHANNELS" {
					hasElevated = true
					break
				}
			}
			if !hasElevated {
				t.Error("Pathfinders role should have elevated permissions")
			}
		}
	}

	if !foundLeader {
		t.Error("Pathfinders role not found in admin roles")
	}

	// Test that dev teams have appropriate permissions
	for _, role := range roleGroup.MemberRoles {
		if len(role.Permissions) == 0 {
			t.Errorf("Role '%s' has no permissions defined", role.Name)
		}
	}
}

func TestConfigurationTypes(t *testing.T) {
	configManager, err := config.NewConfigManagerForTesting()
	if err != nil {
		t.Fatalf("Failed to create config manager: %v", err)
	}

	// Try to load roles config
	err = configManager.LoadRolesConfig()
	if err != nil {
		t.Skipf("Skipping test - roles.json not found: %v", err)
	}

	// Test all configuration types
	configTypes := []string{"default", "gaming", "dev_teams"}

	for _, configType := range configTypes {
		_, err := configManager.GetServerRoles(configType)
		if err != nil {
			t.Errorf("Failed to load '%s' configuration: %v", configType, err)
		}
	}
}

func TestRoleColorParsing(t *testing.T) {
	rm := &RoleManager{}

	testCases := []struct {
		input    string
		expected int
	}{
		{"#ff0000", 0xff0000}, // Red
		{"#00ff00", 0x00ff00}, // Green
		{"#0000ff", 0x0000ff}, // Blue
		{"ff0000", 0xff0000},  // Without #
		{"invalid", 0x99AAB5}, // Invalid should return default
	}

	for _, tc := range testCases {
		result := rm.parseColor(tc.input)
		if result != tc.expected {
			t.Errorf("parseColor(%s) = %d, expected %d", tc.input, result, tc.expected)
		}
	}
}

func TestPermissionCalculation(t *testing.T) {
	rm := &RoleManager{}

	// Test basic permissions
	perms := []string{"VIEW_CHANNEL", "SEND_MESSAGES"}
	calculated := rm.calculatePermissions(perms)

	// VIEW_CHANNEL = 0x00000400, SEND_MESSAGES = 0x00000800
	expected := int64(0x00000400 | 0x00000800)

	if calculated != expected {
		t.Errorf("calculatePermissions(%v) = %d, expected %d", perms, calculated, expected)
	}

	// Test admin permission
	adminPerms := []string{"ADMINISTRATOR"}
	adminCalculated := rm.calculatePermissions(adminPerms)
	expectedAdmin := int64(0x00000008)

	if adminCalculated != expectedAdmin {
		t.Errorf("calculatePermissions(%v) = %d, expected %d", adminPerms, adminCalculated, expectedAdmin)
	}
}
