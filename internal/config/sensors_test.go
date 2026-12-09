package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sensors.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoadSensorsValid(t *testing.T) {
	path := writeTempConfig(t, `
[[sensor]]
driver = "k10temp"
label = "Tctl"
name = "CPU"
group = "cpu"

[[sensor]]
driver = "spd5118"
device = "1-0051"
label = "temp1"
name = "RAM A2"
group = "memory"

[[sensor]]
driver = "nct6687"
label = "fan14"
name = "Top Fan (Out)"
group = "fans"
max = 1200
`)

	sensorsConfig, err := LoadSensors(path)
	if err != nil {
		t.Fatalf("LoadSensors failed: %v", err)
	}
	if len(sensorsConfig.Sensors) != 3 {
		t.Fatalf("got %d sensors, want 3", len(sensorsConfig.Sensors))
	}
	if sensorsConfig.Sensors[1].Device != "1-0051" {
		t.Fatalf("got device %q, want %q", sensorsConfig.Sensors[1].Device, "1-0051")
	}
	if sensorsConfig.Sensors[2].Max != 1200 {
		t.Fatalf("got max %v, want 1200", sensorsConfig.Sensors[2].Max)
	}
}

func TestLoadSensorsInvalid(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "empty",
			content: ``,
		},
		{
			name: "unknown_field",
			content: `
[[sensor]]
driver = "k10temp"
label = "Tctl"
name = "CPU"
group = "cpu"
extra = "nope"
`,
		},
		{
			name: "missing_driver",
			content: `
[[sensor]]
label = "Tctl"
name = "CPU"
group = "cpu"
`,
		},
		{
			name: "negative_max",
			content: `
[[sensor]]
driver = "nct6687"
label = "fan1"
name = "CPU Fan"
group = "fans"
max = -100
`,
		},
		{
			name: "duplicate_name",
			content: `
[[sensor]]
driver = "k10temp"
label = "Tctl"
name = "CPU"
group = "cpu"

[[sensor]]
driver = "amdgpu"
label = "edge"
name = "CPU"
group = "gpu"
`,
		},
		{
			name: "duplicate_matcher",
			content: `
[[sensor]]
driver = "spd5118"
device = "1-0053"
label = "temp1"
name = "RAM B2"
group = "memory"

[[sensor]]
driver = "spd5118"
device = "1-0053"
label = "temp1"
name = "RAM B2 Copy"
group = "memory"
`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTempConfig(t, tc.content)
			if _, err := LoadSensors(path); err == nil {
				t.Fatalf("expected error, got nil")
			}
		})
	}
}

func TestLoadProjectSensorsConfig(t *testing.T) {
	sensorsConfig, err := LoadSensors(filepath.Join("..", "..", "configs", "sensors.toml"))
	if err != nil {
		t.Fatalf("project configs/sensors.toml is invalid: %v", err)
	}
	if len(sensorsConfig.Sensors) == 0 {
		t.Fatalf("expected non-empty sensors list")
	}
}
