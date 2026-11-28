# Affiliate Click Bot - Makefile

.PHONY: all build run dev test clean install-deps install-playwright help

# Default target
all: build

# Build the application
build:
	@echo "Building Affiliate Click Bot..."
	go build -ldflags="-s -w -H=windowsgui" -o bin/autoclick.exe ./cmd/autoclick
	@echo "Build complete: bin/autoclick.exe"

# Build for development (with console)
dev:
	@echo "Building for development..."
	go build -ldflags="-s -w" -o bin/autoclick-dev.exe ./cmd/autoclick
	@echo "Build complete: bin/autoclick-dev.exe"

# Run the application
run: build
	@echo "Running Affiliate Click Bot..."
	./bin/autoclick.exe

# Run in development mode
run-dev: dev
	@echo "Running in development mode..."
	./bin/autoclick-dev.exe

# Install dependencies
install-deps:
	@echo "Installing Go dependencies..."
	go mod tidy
	go mod download

# Install Playwright browsers (if using Playwright)
install-playwright:
	@echo "Installing Playwright browsers..."
	playwright install chromium

# Run tests
test:
	@echo "Running tests..."
	go test -v ./...

# Run tests with coverage
test-coverage:
	@echo "Running tests with coverage..."
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	rm -f coverage.out coverage.html

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...

# Vet code
vet:
	@echo "Vetting code..."
	go vet ./...

# Lint code (requires golangci-lint)
lint:
	@echo "Linting code..."
	golangci-lint run

# Generate config file from example
gen-config:
	@echo "Generating config from example..."
	cp configs/.env.example .env
	@echo "Created .env from example"

# Install to Windows startup (run as admin)
install-autostart:
	@echo "Installing to Windows startup..."
	reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "AffiliateClickBot" /t REG_SZ /d "%CD%\bin\autoclick.exe --minimized" /f

# Uninstall from Windows startup
uninstall-autostart:
	@echo "Uninstalling from Windows startup..."
	reg delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v "AffiliateClickBot" /f

# Create release package
release: clean build
	@echo "Creating release package..."
	mkdir -p release
	cp bin/autoclick.exe release/
	cp configs/config.yaml release/
	cp configs/.env.example release/.env.example
	cp README.md release/
	@echo "Release package in ./release/"

# Run with race detector
race:
	@echo "Running with race detector..."
	go run -race ./cmd/autoclick

# Check for outdated dependencies
outdated:
	@echo "Checking for outdated dependencies..."
	go list -u -m all

# Update dependencies
update-deps:
	@echo "Updating dependencies..."
	go get -u ./...
	go mod tidy

# Help
help:
	@echo "Affiliate Click Bot - Makefile Commands"
	@echo ""
	@echo "Build:"
	@echo "  make build        - Build production binary (no console)"
	@echo "  make dev          - Build development binary (with console)"
	@echo "  make run          - Build and run production"
	@echo "  make run-dev      - Build and run development"
	@echo ""
	@echo "Dependencies:"
	@echo "  make install-deps     - Install Go dependencies"
	@echo "  make update-deps      - Update all dependencies"
	@echo "  make outdated         - Check for outdated deps"
	@echo ""
	@echo "Testing:"
	@echo "  make test           - Run tests"
	@echo "  make test-coverage  - Run tests with coverage report"
	@echo "  make race           - Run with race detector"
	@echo ""
	@echo "Code Quality:"
	@echo "  make fmt            - Format code"
	@echo "  make vet            - Vet code"
	@echo "  make lint           - Lint code (requires golangci-lint)"
	@echo ""
	@echo "Maintenance:"
	@echo "  make clean          - Clean build artifacts"
	@echo "  make gen-config     - Generate .env from example"
	@echo "  make install-autostart  - Install to Windows startup"
	@echo "  make uninstall-autostart - Remove from Windows startup"
	@echo "  make release        - Create release package"
	@echo ""
	@echo "Playwright:"
	@echo "  make install-playwright - Install Playwright browsers"