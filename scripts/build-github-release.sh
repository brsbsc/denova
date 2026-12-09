#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="${ROOT_DIR}/dist/github-release"
BUILD_DIR="${DIST_DIR}/build"
VERSION="${1:-${GITHUB_REF_NAME:-}}"
TARGET="${2:-all}"
# CI owns verification. Packaging consumes its exact-revision frontend artifact;
# standalone builds prepare the frontend once but do not rerun the test suites.
FRONTEND_DIR="${DENOVA_RELEASE_FRONTEND_DIR:-${ROOT_DIR}/web/dist}"

if [[ -z "${VERSION}" ]]; then
  if git -C "${ROOT_DIR}" describe --tags --exact-match >/dev/null 2>&1; then
    VERSION="$(git -C "${ROOT_DIR}" describe --tags --exact-match)"
  else
    VERSION="dev"
  fi
fi

# GitHub Actions sets GITHUB_REPOSITORY; other builds keep the default compiled into the binary.
RELEASE_REPOSITORY="${GITHUB_REPOSITORY:-alfredxw/denova}"
if [[ ! "${RELEASE_REPOSITORY}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
  echo "Error: invalid GITHUB_REPOSITORY: ${RELEASE_REPOSITORY}" >&2
  exit 1
fi
REPOSITORY_LDFLAG=""
if [[ -n "${GITHUB_REPOSITORY:-}" ]]; then
  REPOSITORY_LDFLAG=" -X denova/internal/buildinfo.Repository=${GITHUB_REPOSITORY}"
fi

TARGETS=(
  "linux-arm64:linux:arm64"
  "linux-x64:linux:amd64"
)

require_command() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Error: command not found: $1" >&2
    exit 1
  fi
}

run_pnpm() {
  if command -v pnpm >/dev/null 2>&1; then
    pnpm "$@"
    return
  fi
  npx pnpm "$@"
}

copy_if_exists() {
  local from="$1"
  local to="$2"
  if [[ -e "${from}" ]]; then
    cp -R "${from}" "${to}"
  fi
}

checksum_file() {
  local file="$1"
  local name
  name="$(basename "${file}")"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${file}" | awk -v name="${name}" '{print $1 "  " name}'
    return
  fi
  shasum -a 256 "${file}" | awk -v name="${name}" '{print $1 "  " name}'
}

release_version_without_prefix() {
  printf '%s' "${VERSION#v}"
}

extract_release_brief() {
  local release_tag="$1"
  awk -v release_heading="## [${release_tag}]" '
    index($0, release_heading) == 1 { in_release = 1; next }
    in_release && /^## \[/ { exit }
    in_release && $0 == "### Brief / 简要说明" { in_brief = 1; found = 1; next }
    in_brief && /^### / { exit }
    in_brief { print }
    END {
      if (!found) {
        print "CHANGELOG.md is missing a Brief section for " release_heading > "/dev/stderr"
        exit 1
      }
    }
  '
}

validate_release_metadata() {
  if [[ "${VERSION}" == "dev" ]]; then
    return
  fi
  local expected web_version release_tag
  expected="$(release_version_without_prefix)"
  release_tag="v${expected}"
  web_version="$(node -p "require('./web/package.json').version")"
  if [[ "${web_version}" != "${expected}" ]]; then
    echo "Error: release ${release_tag} does not match web version ${web_version}" >&2
    exit 1
  fi
  if ! grep -Fq "## [${release_tag}]" CHANGELOG.md; then
    echo "Error: CHANGELOG.md is missing ${release_tag}" >&2
    exit 1
  fi
  extract_release_brief "${release_tag}" < CHANGELOG.md >/dev/null
  if ! grep -Fq "<strong>${release_tag}</strong>" README.md || ! grep -Fq "<strong>${release_tag}</strong>" README.en.md; then
    echo "Error: both README files must identify ${release_tag} as the current version" >&2
    exit 1
  fi
}

require_command go
require_command node
require_command tar

if [[ ! "${VERSION}" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
  echo "Error: invalid release version: ${VERSION}" >&2
  exit 1
fi
if [[ "${TARGET}" != all ]]; then
  selected=()
  for target in "${TARGETS[@]}"; do
    if [[ "${target%%:*}" == "${TARGET}" ]]; then selected+=("${target}"); fi
  done
  if [[ ${#selected[@]} -ne 1 ]]; then
    echo "Error: unsupported release target: ${TARGET}" >&2
    exit 1
  fi
  TARGETS=("${selected[@]}")
fi

echo "==> Building Linux Docker bundles version=${VERSION} target=${TARGET}"
cd "${ROOT_DIR}"
validate_release_metadata
if [[ -z "${DENOVA_RELEASE_FRONTEND_DIR:-}" ]]; then
  echo "==> Preparing frontend (run CI separately before publishing)"
  run_pnpm -C "${ROOT_DIR}/web" install --frozen-lockfile
  run_pnpm -C "${ROOT_DIR}/web" check:i18n
  run_pnpm -C "${ROOT_DIR}/web" build
fi
if [[ ! -s "${FRONTEND_DIR}/index.html" ]]; then
  echo "Error: missing built frontend: ${FRONTEND_DIR}/index.html" >&2
  exit 1
fi
mkdir -p "${DIST_DIR}" "${BUILD_DIR}"
# Release builds serve only the frontend embedded in this exact binary.
# Only generated directories below this checkout are replaced.
rm -rf "${ROOT_DIR}/internal/webfs/dist"
cp -R "${FRONTEND_DIR}" "${ROOT_DIR}/internal/webfs/dist"

echo "==> Compiling and packaging"
for target in "${TARGETS[@]}"; do
  IFS=":" read -r key goos goarch <<<"${target}"
  package_name="denova-webui-${VERSION}-${key}"
  package_dir="${BUILD_DIR}/${package_name}/denova"
  rm -rf "${BUILD_DIR}/${package_name}"
  mkdir -p "${package_dir}"

  echo "  -> ${key}"
  binary_version="${VERSION#v}"
  CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" \
    go build -tags embedweb -trimpath -ldflags "-s -w -X denova/internal/buildinfo.Version=${binary_version}${REPOSITORY_LDFLAG}" -o "${package_dir}/denova" ./cmd/denova

  go run ./scripts/ripgrep-assets \
    -target "${key}" \
    -destination "${package_dir}"

  chmod 0755 "${package_dir}/denova"

  mkdir -p "${package_dir}/web"
  cp -R "${ROOT_DIR}/skills" "${package_dir}/skills"
  copy_if_exists "${ROOT_DIR}/config.toml" "${package_dir}/"
  copy_if_exists "${ROOT_DIR}/README.md" "${package_dir}/"
  copy_if_exists "${ROOT_DIR}/README.en.md" "${package_dir}/"
  copy_if_exists "${ROOT_DIR}/CHANGELOG.md" "${package_dir}/"
  copy_if_exists "${ROOT_DIR}/LICENSE" "${package_dir}/"

  (
    cd "${BUILD_DIR}/${package_name}"
    tar -czf "${DIST_DIR}/${package_name}.tar.gz" denova
  )
done

echo "==> Writing checksums.txt"
: > "${DIST_DIR}/checksums.txt"
for file in "${DIST_DIR}"/denova-webui-"${VERSION}"-*.tar.gz; do
  [[ -f "${file}" ]] || continue
  checksum_file "${file}" >> "${DIST_DIR}/checksums.txt"
done

echo "==> Linux Docker bundles ready: ${DIST_DIR}"
find "${DIST_DIR}" -maxdepth 1 -type f -print | sort
