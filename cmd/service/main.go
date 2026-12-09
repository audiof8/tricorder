package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/audiof8/tricorder/internal/collector"
	"github.com/audiof8/tricorder/internal/config"
	"github.com/audiof8/tricorder/internal/hwmon"
	"github.com/audiof8/tricorder/internal/procfs"
	"github.com/audiof8/tricorder/internal/server"
	"github.com/audiof8/tricorder/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "tricorder: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath string
		addr       string
		interval   time.Duration
		history    time.Duration
	)

	flag.StringVar(&configPath, "config", "configs/sensors.toml", "path to sensors TOML config")
	flag.StringVar(&addr, "addr", ":8080", "HTTP listen address")
	flag.DurationVar(&interval, "interval", 10*time.Second, "sensor polling interval")
	flag.DurationVar(&history, "history", 15*time.Minute, "history retention duration")
	flag.Parse()

	if interval <= 0 {
		return fmt.Errorf("interval must be positive, got %v", interval)
	}
	if history < interval {
		return fmt.Errorf("history (%v) must be >= interval (%v)", history, interval)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	sensorsConfig, err := config.LoadSensors(configPath)
	if err != nil {
		return err
	}

	descriptors := make([]store.Descriptor, len(sensorsConfig.Sensors))
	rules := make([]collector.Rule, len(sensorsConfig.Sensors))
	for i, sensor := range sensorsConfig.Sensors {
		descriptors[i] = store.Descriptor{Name: sensor.Name, Group: sensor.Group, Max: sensor.Max}
		rules[i] = collector.Rule{Driver: sensor.Driver, Device: sensor.Device, Label: sensor.Label}
	}

	capacity := int(math.Ceil(float64(history)/float64(interval))) + 1
	metricsStore := store.New(descriptors, capacity)
	hwmonReader := hwmon.NewReader("")
	procfsReader := procfs.NewReader("")
	metricsCollector := collector.New(rules, metricsStore, interval, logger, hwmonReader, procfsReader)
	httpServer := server.New(addr, metricsStore, logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting tricorder",
		"config", configPath,
		"sensors", len(sensorsConfig.Sensors),
		"interval", interval,
		"history", history,
		"capacity", capacity,
	)

	var wg sync.WaitGroup
	wg.Go(func() {
		metricsCollector.Run(ctx)
	})

	err = httpServer.Run(ctx)
	stop()
	wg.Wait()

	return err
}
