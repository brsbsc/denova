# Container builds and GHCR publishing

This repository builds and publishes multi-architecture Docker images (`linux/amd64`, `linux/arm64`) strictly from its own source to `ghcr.io/brsbsc/denova`. It does not build Windows/macOS installers or desktop packages, and it does not create GitHub Releases.

## Publishing workflows

Two Linux-only (`ubuntu-latest`) workflows handle GHCR publication using the built-in `GITHUB_TOKEN` (requiring only `packages: write`, with no separate PAT):

1. **`Release` (`.github/workflows/release.yml`)**: Triggered by pushing a `v*` tag (such as `v0.9.0` or `v0.9.0fix1`) or via manual `workflow_dispatch`.
   - Verifies that the exact tagged commit passed full Linux CI (`Full CI`) and downloads its tested frontend artifact, dispatching and waiting for a full run if none exists.
   - Runs `scripts/build-github-release.sh` for `linux-x64` and `linux-arm64` only, compiling `denova` with the embedded frontend and bundling Skills, bundled ripgrep, and licenses (without `denova-updater`).
   - Extracts bundles into `dist/docker/{amd64,arm64}`, builds both `linux/amd64` and `linux/arm64`, and runs `docker/smoke-test.sh` against each architecture: version check, HTTP frontend, unauthenticated access rejection, login and settings access, managed external Agent CLI & web OAuth metadata, `/data/.local/bin` permissions, absence of `denova-updater`, non-root execution (UID `10001`), and configuration/session persistence across restart.
   - After both architectures pass smoke tests, pushes `ghcr.io/brsbsc/denova:<tag>` (and moves `ghcr.io/brsbsc/denova:latest` unless opted out on manual dispatch) with `org.opencontainers.image.revision` recording the exact source commit.
2. **`Publish Docker image` (`.github/workflows/docker-image.yml`)**: Manual `workflow_dispatch` workflow to build, smoke-test, and publish `linux/amd64` and `linux/arm64` images for an existing verified Git tag without re-running the Full CI gate.

## First-time setup

1. Enable workflows in the repository's **Actions** tab and allow `packages: write` for `GITHUB_TOKEN`. If the GHCR package already exists, grant this repository access under the package's **Actions access** settings.
2. After the first publication, inspect **Packages → denova → Package settings** and set visibility to Public for anonymous pulls (a public repository does not automatically make its package public).
3. Publishing jobs are gated to `brsbsc/denova`. Other forks must update the repository condition in the workflows and the Compose image address.

## Run the container

Create `docker/.env` at the repository root (ignored by Git) with initial credentials:

```dotenv
DENOVA_USERNAME=admin
DENOVA_PASSWORD=replace-with-your-own-password
DENOVA_IMAGE_TAG=latest
```

Passwords must contain 1–72 UTF-8 bytes. From the repository root, in either PowerShell or Bash:

```sh
docker compose --env-file docker/.env -f docker/compose.yml up -d
```

Open `http://localhost:8080` and sign in. Compose publishes only on the host loopback address by default. Use `8080:8080` for LAN access, and an HTTPS reverse proxy for internet access.

The container prepares volume permissions at startup, then runs the application as UID/GID `10001:10001`. The `denova-data` named volume persists `/data`, including application data in `/data/.denova`, logs in `/data/log`, on-demand managed external Agent CLI binaries in `/data/.local/bin`, and CLI credentials in `/data/.gemini`, `/data/.claude`, and `/data/.codex` (plus `/data/.local/share/keyrings` when present). Initialization rejects symbolic links at these managed paths, ensures `/data/.local/bin` exists, and adjusts ownership only inside managed directories while preserving file contents and permission bits; it does not recursively change other user directories under `/data` or follow symbolic links. `DENOVA_DIR` must remain inside `/data`. Host bind mounts must allow ownership initialization. Read-only mounts or NFS/NAS filesystems restricting chown require host-side permissions for that UID and Compose `user: "10001:10001"` to skip ownership preparation. External Projects require additional mounts; the named volume does not include arbitrary host files.

The image enables container-adapted external runtime sandboxing (`DENOVA_CONTAINER_SANDBOX=1`) and the managed CLI directory (`DENOVA_MANAGED_CLI_DIR=/data/.local/bin`) by default, allowing Antigravity CLI (`agy`), Claude Code (`claude`), and Codex (`codex`) to run under standard `docker compose up` (non-root UID `10001`, default seccomp, no `--privileged`). Under **Settings → Agents → Runtime**, you can install verified official binaries on demand into `/data/.local/bin`, check for and apply updates, and sign in or out via unified web OAuth (with credentials persisted under `/data` across container recreations), or fall back to built-in terminal presets (`codex`, `claude`, `agy`). Background automatic updates apply only to already-installed managed CLIs and can be toggled under **Settings → Updates**; the CLIs' own background auto-updaters are disabled (`AGY_CLI_DISABLE_AUTO_UPDATE=true`, `DISABLE_AUTOUPDATER=1`) to avoid conflicts with Denova's managed updater.

The first startup writes network settings and a bcrypt password hash only when no user `config.toml` exists. Existing settings are never replaced. Environment credentials initialize a new volume only; change subsequent passwords through application settings. Imported configurations must enable `allow_lan_access` and provide `remote_access_username` and `remote_access_password_hash`. Disabling LAN access in the application makes the container port unreachable.

Upgrade by pulling the new image and recreating the container while keeping its data volume. Do not run `down -v`, which deletes the volume:

```sh
docker compose --env-file docker/.env -f docker/compose.yml pull
docker compose --env-file docker/.env -f docker/compose.yml up -d
```

To roll back, select an earlier `DENOVA_IMAGE_TAG` and recreate the container. Back up the data volume before upgrades: rolling back an image does not reverse data migrations.

## Validation

Local verification and standard CI run the Linux bundle packaging tests, container entrypoint unit tests, and shell syntax checks:

```sh
bash scripts/build-github-release_test.sh
python3 -B -m unittest discover -s docker -p test_entrypoint.py
bash -n docker/smoke-test.sh
sh -n docker/prepare-data.sh
```

The publishing workflows perform actual multi-arch image builds and smoke tests with isolated volumes for both architectures. They do not use development services, real model credentials, or user data.

References: [GitHub Container registry permissions and visibility](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry), [Docker multi-platform builds](https://docs.docker.com/build/building/multi-platform/).
