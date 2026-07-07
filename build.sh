#!/usr/bin/env bash
# Copyright (C) 2026 Joshua Goldstein

# build.sh - Build script for FlightScan API.
# Usage: ./build.sh [target] [options]
# Targets: local, linux, windows, darwin, all, package, clean
# Options: dev, --dev (development build), release, --release (optimized build)

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Paths — apps live relative to this script
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$SCRIPT_DIR/apps/api"
WEB_DIR="$SCRIPT_DIR/apps/web"
MOBILE_DIR="$SCRIPT_DIR/apps/mobile"
CONFIG_FILE="$SCRIPT_DIR/config.json"

# Project information
PROJECT_NAME="flightscan"

# config.json at the repo root is the single source of truth for the version —
# apps/web/package.json and apps/mobile/package.json are kept in sync with it
# (see sync_package_versions below), and this script uses it directly.
if [[ -f "$CONFIG_FILE" ]]; then
    VERSION=$(grep -o '"version"[[:space:]]*:[[:space:]]*"[^"]*"' "$CONFIG_FILE" | head -1 | sed -E 's/.*"([^"]*)"$/\1/')
fi
if [[ -z "${VERSION:-}" ]]; then
    echo -e "${RED}[ERROR]${NC} Could not read \"version\" from ${CONFIG_FILE}"
    exit 1
fi

BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT=$(git -C "$SCRIPT_DIR" rev-parse --short HEAD 2>/dev/null || echo "unknown")

# Build flags — stripped for release, full debug info for dev
LDFLAGS_RELEASE="-s -w"
LDFLAGS_DEV=""

# Default values
TARGET="local"
BUILD_TYPE="dev"
OUTPUT_DIR="$SCRIPT_DIR/dist"
SKIP_TESTS=false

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
        --skip-tests|skip-tests)
            SKIP_TESTS=true
            shift
            ;;
        local|linux|windows|darwin|all|package|clean)
            TARGET="$1"
            shift
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            echo "Usage: $0 [target] [options]"
            echo "Targets: local, linux, windows, darwin, all, package, clean"
            echo "Options: dev, --dev (development build), release, --release (optimized build), --skip-tests (skip running tests)"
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
    if [[ "${SKIP_TESTS}" == "true" ]]; then
        print_warning "Skipping tests (--skip-tests)"
        return
    fi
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

# ─── Version sync ─────────────────────────────────────────────────────────────
# Keep each package's package.json "version" field in sync with config.json.
sync_package_versions() {
    local pkg
    for pkg in "$WEB_DIR/package.json" "$MOBILE_DIR/package.json"; do
        if [[ -f "$pkg" ]]; then
            sed -i -E "s/(\"version\"[[:space:]]*:[[:space:]]*)\"[^\"]*\"/\1\"${VERSION}\"/" "$pkg"
        fi
    done
    print_info "Synced package.json versions to ${VERSION}"
}

# ─── Deploy packaging ─────────────────────────────────────────────────────────
WEB_DIST_DIR="$WEB_DIR/dist/flightscan-web"

# Build the Angular production bundle.
build_web() {
    print_info "Building Angular production bundle..."
    ( cd "$WEB_DIR" && npm run build:prod )
    print_success "Angular build complete"
}

# Tar up the built Angular static files — just the production bundle, nothing else.
tar_web() {
    if [[ ! -d "${WEB_DIST_DIR}/browser" ]]; then
        print_error "Angular build output not found at ${WEB_DIST_DIR}/browser — did the build fail?"
        exit 1
    fi
    print_info "Archiving web build..."
    tar -czf "${OUTPUT_DIR}/flightscan-web.tar.gz" \
        -C "${WEB_DIST_DIR}" --transform 's,^browser,web,' browser
    print_success "Created ${OUTPUT_DIR}/flightscan-web.tar.gz"
}

# Assemble everything needed for a production deploy — the linux binary and the
# web bundle — into one reviewable tarball. Stages into a fresh temp dir and
# copies only the named artifacts, so nothing extraneous (stray binaries from
# earlier builds, source, .git, node_modules, dev artifacts) ends up inside it.
package_deploy() {
    local binary="${OUTPUT_DIR}/${PROJECT_NAME}-linux-amd64"
    if [[ ! -f "$binary" ]]; then
        print_error "Missing ${binary} — build it first."
        exit 1
    fi
    if [[ ! -f "${OUTPUT_DIR}/flightscan-web.tar.gz" ]]; then
        print_error "Missing ${OUTPUT_DIR}/flightscan-web.tar.gz — build it first."
        exit 1
    fi

    local stage
    stage="$(mktemp -d)"
    trap 'rm -rf "$stage"' RETURN

    cp "$binary" "$stage/flightscan"
    cp "${OUTPUT_DIR}/flightscan-web.tar.gz" "$stage/"

    cat > "$stage/MANIFEST.txt" <<EOF
FlightScan deploy package
  version:    ${VERSION}
  git commit: ${GIT_COMMIT}
  built:      ${BUILD_TIME}
  build type: ${BUILD_TYPE}

Contents:
  flightscan            - Go API binary (linux/amd64)
  flightscan-web.tar.gz - Angular production bundle (extracts to a "web/" dir)

Deploy (see "Deploy FlightScan to EC2.docx" — adjust host/paths as needed):
  scp flightscan ubuntu@flightscan.new-leaf.com:~/flightscan
  ssh ubuntu@flightscan.new-leaf.com \\
    "sudo mv ~/flightscan /usr/local/bin/flightscan && \\
     sudo chmod +x /usr/local/bin/flightscan && \\
     sudo systemctl restart flightscan"

  tar xzf flightscan-web.tar.gz
  rsync -av --delete web/ ubuntu@flightscan.new-leaf.com:/var/www/flightscan/
EOF

    local pkg_name="${PROJECT_NAME}-deploy-${VERSION}-${GIT_COMMIT}.tar.gz"
    tar -czf "${OUTPUT_DIR}/${pkg_name}" -C "$stage" .
    print_success "Created ${OUTPUT_DIR}/${pkg_name}"

    print_info "Package contents:"
    tar -tzf "${OUTPUT_DIR}/${pkg_name}" | sed 's|^\./||' | grep -v '^$'
}

# Ensure output directory exists
mkdir -p "${OUTPUT_DIR}"

# Main build logic
if [[ "${TARGET}" != "clean" ]]; then
    sync_package_versions
fi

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
    "package")
        if [[ "${BUILD_TYPE}" == "dev" ]]; then
            print_warning "Packaging without --release — binary will be unstripped/larger. Add --release for a production deploy."
        fi
        run_tests
        build_target "linux" "amd64" "${PROJECT_NAME}-linux-amd64"
        build_web
        tar_web
        package_deploy
        ;;
    *)
        print_error "Unknown target: ${TARGET}"
        echo "Usage: $0 [target] [options]"
        echo "Targets: local, linux, windows, darwin, all, package, clean"
        echo "Options: --dev (development build), --release (optimized build), --skip-tests (skip running tests)"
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
