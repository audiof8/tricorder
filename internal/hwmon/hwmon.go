package hwmon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/audiof8/tricorder/internal/metric"
)

const defaultRoot = "/sys/class/hwmon"

type Reader struct {
	root string
}

func NewReader(root string) *Reader {
	if root == "" {
		root = defaultRoot
	}
	return &Reader{root: root}
}

func (r *Reader) Read(ctx context.Context) ([]metric.Raw, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	dirs, err := os.ReadDir(r.root)
	if err != nil {
		return nil, fmt.Errorf("read hwmon root %q: %v", r.root, err)
	}

	type channelKey struct {
		unit  string
		label string
	}

	var readings []metric.Raw

	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(dir.Name(), "hwmon") {
			continue
		}

		hwmonPath := filepath.Join(r.root, dir.Name())
		driver := readString(filepath.Join(hwmonPath, "name"))
		if driver == "" {
			continue
		}

		device := deviceID(hwmonPath)
		entries, err := os.ReadDir(hwmonPath)
		if err != nil {
			continue
		}

		seen := make(map[channelKey]struct{})

		for _, e := range entries {
			if e.IsDir() {
				continue
			}

			name := e.Name()
			if !strings.HasSuffix(name, "_input") {
				continue
			}

			var unit string
			var div float64
			switch {
			case strings.HasPrefix(name, "temp"):
				// Linux hwmon ABI reports temperatures in millidegrees Celsius.
				unit = metric.UnitCelsius
				div = 1000
			case strings.HasPrefix(name, "fan"):
				unit = metric.UnitRPM
				div = 1
			default:
				continue
			}

			channel := strings.TrimSuffix(name, "_input")
			label := readString(filepath.Join(hwmonPath, channel+"_label"))
			if label == "" {
				label = channel
			}

			// Some drivers (e.g. nct6687) expose duplicate labels on the same chip.
			ck := channelKey{unit: unit, label: label}
			if _, dup := seen[ck]; dup {
				continue
			}

			val, err := strconv.ParseFloat(readString(filepath.Join(hwmonPath, name)), 64)
			if err != nil {
				continue
			}

			seen[ck] = struct{}{}
			readings = append(readings, metric.Raw{
				Driver: driver,
				Device: device,
				Label:  label,
				Value:  val / div,
				Unit:   unit,
			})
		}
	}

	return readings, nil
}

func readString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func deviceID(path string) string {
	p, err := filepath.EvalSymlinks(filepath.Join(path, "device"))
	if err != nil {
		return ""
	}
	return filepath.Base(p)
}
