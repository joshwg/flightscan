#!/usr/bin/env bash
# Copyright (C) 2026 Joshua Goldstein

# build.sh - Build script for FlightScan API.
# Usage: ./build.sh [target] [options]
# Targets: local, linux, windows, darwin, all, clean
# Options: dev, --dev (development build), release, --release (optimized build)

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Paths — API module lives at apps/api relative to this script
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$SCRIPT_DIR/apps/api"

# Project information
PROJECT_NAME="flightscan"
VERSION=$(date +"%Y.%m.%d")
BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT=$(git -C "$SCRIPT_DIR" rev-parse --short HEAD 2>/dev/null || echo "unknown")

# Build flags — stripped for release, full debug info for dev
LDFLAGS_RELEASE="-s -w"
LDFLAGS_DEV=""

# Default values
TARGET="local"
BUILD_TYPE="dev"
OUTPUT_DIR="$SCRIPT_DIR/bin"

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --dev|dev)
            BUILD_TYPE="dev"
            shift
            ;;
        --release|release)
            BUILD_TYPE="release"
            shift
            ;;
        local|linux|windows|darwin|all|clean)
            TARGET="$1"
            shift
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            echo "Usage: $0 [target] [options]"
            echo "Targets: local, linux, windows, darwin, all, clean"
            echo "Options: dev, --dev (development build), release, --release (optimized build)"
            exit 1
            ;;
    esac
done

# Helper functions
print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Clean build artifacts
clean_build() {
    print_info "Cleaning build artifacts..."
    rm -rf "${OUTPUT_DIR}"
    print_success "Clean completed"
}

# Build function — all go commands run inside apps/api
build_target() {
    local os=$1
    local arch=$2
    local output_name=$3

    local ldflags
    if [[ "${BUILD_TYPE}" == "release" ]]; then
        ldflags="${LDFLAGS_RELEASE}"
    else
        ldflags="${LDFLAGS_DEV}"
    fi

    if [[ "${os}" == "local" ]]; then
        print_info "Building for local host (${BUILD_TYPE})..."
        ( cd "$API_DIR" && go build ${ldflags:+-ldflags="${ldflags}"} -o "${OUTPUT_DIR}/${output_name}" . )
    else
        print_info "Building ${os}/${arch} (${BUILD_TYPE})..."
        ( cd "$API_DIR" && GOOS=${os} GOARCH=${arch} go build ${ldflags:+-ldflags="${ldflags}"} -o "${OUTPUT_DIR}/${output_name}" . )
    fi

    print_success "Built ${OUTPUT_DIR}/${output_name}"
}

# Run tests from the API module directory
run_tests() {
    print_info "Running tests..."
    local test_result=0
    ( cd "$API_DIR" && go test ./... ) || test_result=$?

    if [[ $test_result -eq 0 ]]; then
        print_success "All tests passed"
    else
        print_warning "Tests failed — continuing with build"
        print_warning "Fix test failures before a production deployment"
    fi
}

# Ensure output directory exists
mkdir -p "${OUTPUT_DIR}"

# Main build logic
case "${TARGET}" in
    "clean")
        clean_build
        exit 0
        ;;
    "local")
        run_tests
        build_target "local" "" "${PROJECT_NAME}"
        ;;
    "linux")
        run_tests
        build_target "linux" "amd64" "${PROJECT_NAME}-linux-amd64"
        build_target "linux" "arm64" "${PROJECT_NAME}-linux-arm64"
        ;;
    "windows")
        run_tests
        build_target "windows" "amd64" "${PROJECT_NAME}-windows-amd64.exe"
        build_target "windows" "arm64" "${PROJECT_NAME}-windows-arm64.exe"
        ;;
    "darwin")
        run_tests
        build_target "darwin" "amd64" "${PROJECT_NAME}-darwin-amd64"
        build_target "darwin" "arm64" "${PROJECT_NAME}-darwin-arm64"
        ;;
    "all")
        run_tests
        build_target "local" "" "${PROJECT_NAME}"
        build_target "linux" "amd64" "${PROJECT_NAME}-linux-amd64"
        build_target "linux" "arm64" "${PROJECT_NAME}-linux-arm64"
        build_target "windows" "amd64" "${PROJECT_NAME}-windows-amd64.exe"
        build_target "windows" "arm64" "${PROJECT_NAME}-windows-arm64.exe"
        build_target "darwin" "amd64" "${PROJECT_NAME}-darwin-amd64"
        build_target "darwin" "arm64" "${PROJECT_NAME}-darwin-arm64"
        ;;
    *)
        print_error "Unknown target: ${TARGET}"
        echo "Usage: $0 [target] [options]"
        echo "Targets: local, linux, windows, darwin, all, clean"
        echo "Options: --dev (development build), --release (optimized build)"
        exit 1
        ;;
esac

print_success "Build completed!"
print_info "Build type : ${BUILD_TYPE}"
print_info "Output dir : ${OUTPUT_DIR}"
print_info "Version    : ${VERSION}"
print_info "Git commit : ${GIT_COMMIT}"

print_info "Build artifacts:"
ls -la "${OUTPUT_DIR}/"
