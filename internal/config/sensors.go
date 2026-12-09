package config

import (
	"bytes"
	"fmt"
	"math"
	"os"

	toml "github.com/pelletier/go-toml/v2"
)

type SensorsConfig struct {
	Sensors []Sensor `toml:"sensor"`
}

type Sensor struct {
	Driver string  `toml:"driver"`
	Device string  `toml:"device"`
	Label  string  `toml:"label"`
	Name   string  `toml:"name"`
	Group  string  `toml:"group"`
	Max    float64 `toml:"max"`
}

func LoadSensors(path string) (SensorsConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return SensorsConfig{}, fmt.Errorf("read config %q: %v", path, err)
	}

	var sensorsConfig SensorsConfig
	decoder := toml.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sensorsConfig); err != nil {
		return SensorsConfig{}, fmt.Errorf("decode config %q: %v", path, err)
	}

	if err := validateSensors(sensorsConfig); err != nil {
		return SensorsConfig{}, fmt.Errorf("validate config %q: %v", path, err)
	}

	return sensorsConfig, nil
}

func validateSensors(sensorsConfig SensorsConfig) error {
	if len(sensorsConfig.Sensors) == 0 {
		return fmt.Errorf("no sensors configured")
	}

	type matcherKey struct {
		driver string
		device string
		label  string
	}

	seenNames := make(map[string]struct{}, len(sensorsConfig.Sensors))
	seenMatchers := make(map[matcherKey]struct{}, len(sensorsConfig.Sensors))

	for i, sensor := range sensorsConfig.Sensors {
		if sensor.Driver == "" {
			return fmt.Errorf("sensor[%d]: driver is required", i)
		}
		if sensor.Label == "" {
			return fmt.Errorf("sensor[%d]: label is required", i)
		}
		if sensor.Name == "" {
			return fmt.Errorf("sensor[%d]: name is required", i)
		}
		if sensor.Group == "" {
			return fmt.Errorf("sensor[%d]: group is required", i)
		}
		if sensor.Max < 0 || math.IsNaN(sensor.Max) || math.IsInf(sensor.Max, 0) {
			return fmt.Errorf("sensor[%d]: max must be a non-negative finite number", i)
		}

		if _, exists := seenNames[sensor.Name]; exists {
			return fmt.Errorf("sensor[%d]: duplicate name %q", i, sensor.Name)
		}
		seenNames[sensor.Name] = struct{}{}

		matcher := matcherKey{driver: sensor.Driver, device: sensor.Device, label: sensor.Label}
		if _, exists := seenMatchers[matcher]; exists {
			return fmt.Errorf("sensor[%d]: duplicate matcher (driver=%q, device=%q, label=%q)", i, sensor.Driver, sensor.Device, sensor.Label)
		}
		seenMatchers[matcher] = struct{}{}
	}

	return nil
}
