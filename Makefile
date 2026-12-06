BINARY := tricorder
INSTALL_BIN := /usr/local/bin/$(BINARY)
INSTALL_CFG_DIR := /etc/tricorder
INSTALL_CFG := $(INSTALL_CFG_DIR)/sensors.toml
SERVICE_FILE := /etc/systemd/system/tricorder.service

.PHONY: build test vet install install-service update clean

build:
	go build -o $(BINARY) ./cmd/service

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

install: build
	sudo install -m 755 $(BINARY) $(INSTALL_BIN)
	sudo install -d $(INSTALL_CFG_DIR)
	sudo install -m 644 configs/sensors.toml $(INSTALL_CFG)
	rm -f $(BINARY)

install-service: install
	sudo install -m 644 deploy/tricorder.service $(SERVICE_FILE)
	sudo systemctl daemon-reload
	sudo systemctl enable --now tricorder

update: install
	sudo systemctl restart tricorder

clean:
	rm -f $(BINARY)
