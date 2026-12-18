# Installation

Install reco as a binary or as a container image.

## Artifacts

| Artifact | Platforms | Location |
|---|---|---|
| Binary | Linux, macOS, and Windows, each for amd64 and arm64 | [GitHub Releases](https://github.com/tmknom/reco/releases) |
| Container image | `linux/amd64`, `linux/arm64` | `ghcr.io/tmknom/reco` |

## Install the binary

Run the commands that match your OS and CPU architecture. This document shows the steps for installing `v0.1.1`.

### macOS

#### arm64 (Apple silicon)

```bash
curl -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_darwin_arm64
sudo install -m 0755 reco_0.1.1_darwin_arm64 /usr/local/bin/reco
```

#### amd64 (Intel)

```bash
curl -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_darwin_amd64
sudo install -m 0755 reco_0.1.1_darwin_amd64 /usr/local/bin/reco
```

### Linux

#### amd64

```bash
curl -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_linux_amd64
sudo install -m 0755 reco_0.1.1_linux_amd64 /usr/local/bin/reco
```

#### arm64

```bash
curl -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_linux_arm64
sudo install -m 0755 reco_0.1.1_linux_arm64 /usr/local/bin/reco
```

### Windows

Run the commands in PowerShell. In some PowerShell versions `curl` is an alias of `Invoke-WebRequest`, so write `curl.exe`.

#### amd64

```powershell
curl.exe -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_windows_amd64.exe
New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\Programs\reco" | Out-Null
Copy-Item -Force reco_0.1.1_windows_amd64.exe "$env:LOCALAPPDATA\Programs\reco\reco.exe"
```

#### arm64

```powershell
curl.exe -fsSLO https://github.com/tmknom/reco/releases/download/v0.1.1/reco_0.1.1_windows_arm64.exe
New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\Programs\reco" | Out-Null
Copy-Item -Force reco_0.1.1_windows_arm64.exe "$env:LOCALAPPDATA\Programs\reco\reco.exe"
```

Only the first time you install, add the directory to your user `PATH`. The changed `PATH` takes effect in PowerShell windows you open afterward.

```powershell
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:LOCALAPPDATA\Programs\reco", "User")
```

### Check that the installed reco works

Show the version. If the version you installed is shown, such as `0.1.1`, the installation is complete.

```bash
reco --version
```

Next, show the current settings of a repository. Replace `OWNER/REPO` with your own repository. reco uses the token of the GitHub CLI that you logged in to with `gh auth login` ([Authentication](authentication.md)).

```bash
reco show --repo OWNER/REPO
```

## Run the container image

Pull the container image by a version tag such as `v0.1.1`.

```bash
docker pull ghcr.io/tmknom/reco:v0.1.1
```

The container image does not include `gh`, so pass the token in the `GH_TOKEN` environment variable. Run the following in the directory that holds the configuration file.

```bash
GH_TOKEN=$(gh auth token) docker run --rm -it -e GH_TOKEN \
  -v "$PWD":/work -w /work \
  ghcr.io/tmknom/reco:v0.1.1 plan
```

## References

- [Verification](verification.md): How to verify with GitHub Attestations that the binary and the container image were built by reco's release workflow
- [Authentication](authentication.md): When reco uses the `gh` token, how to pass a token in an environment variable, and the role the token owner needs
