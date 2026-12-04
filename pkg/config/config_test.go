package config

import (
	"os"
	"testing"
)

func TestConfigPriority(t *testing.T) {
	c := Get()
	c.mu.Lock()
	c.settings["display_errors"] = "On"
	c.mu.Unlock()

	// 1. Initially it should be On (from map)
	if !c.GetBool("display_errors") {
		t.Errorf("Expected display_errors to be true")
	}

	// 2. Set environment variable, it should override
	os.Setenv("GOPHP_DISPLAY_ERRORS", "Off")
	defer os.Unsetenv("GOPHP_DISPLAY_ERRORS")

	if c.GetBool("display_errors") {
		t.Errorf("Expected display_errors to be false (overridden by ENV)")
	}

	// 3. Test multi-dot key
	c.mu.Lock()
	c.settings["date.timezone"] = "UTC"
	c.mu.Unlock()

	if c.GetValue("date.timezone") != "UTC" {
		t.Errorf("Expected date.timezone to be UTC")
	}

	os.Setenv("GOPHP_DATE_TIMEZONE", "Asia/Shanghai")
	defer os.Unsetenv("GOPHP_DATE_TIMEZONE")

	if c.GetValue("date.timezone") != "Asia/Shanghai" {
		t.Errorf("Expected date.timezone to be Asia/Shanghai (overridden by ENV)")
	}
}

func TestConfigCaseInsensitive(t *testing.T) {
	c := Get()
	c.mu.Lock()
	c.settings["display_errors"] = "On"
	c.mu.Unlock()

	if !c.GetBool("DISPLAY_ERRORS") {
		t.Errorf("Expected DISPLAY_ERRORS (uppercase) to be true")
	}
}
