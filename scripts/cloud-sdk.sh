#!/usr/bin/env bash
# Cloud sessions only: installs the Android SDK, which scripts/screenshot.sh runs when it's missing.
# Gradle downloads the platform and build tools it wants once the licences are accepted. Maven Central
# limits cloud machines, so Gradle uses Google's mirror of it. Log: /tmp/cloud-sdk.log.
set -euo pipefail
[ "${CLAUDE_CODE_REMOTE:-}" = true ] || { echo "cloud-sdk.sh is only for cloud sessions" >&2; exit 1; }
cd "$(dirname "$(realpath "$0")")/.."

sdk=${ANDROID_HOME:-$HOME/android-sdk}
if [ ! -x "$sdk/cmdline-tools/latest/bin/sdkmanager" ]; then
  tmp=$(mktemp -d)
  curl -fsSL --retry 3 -o "$tmp/tools.zip" https://dl.google.com/android/repository/commandlinetools-linux-14742923_latest.zip
  unzip -q "$tmp/tools.zip" -d "$tmp"
  mkdir -p "$sdk/cmdline-tools"
  mv "$tmp/cmdline-tools" "$sdk/cmdline-tools/latest"
  rm -rf "$tmp"
fi
# `yes` ends with SIGPIPE once sdkmanager stops reading; that's not a failure.
{ yes 2>/dev/null || true; } | "$sdk/cmdline-tools/latest/bin/sdkmanager" --licenses >/tmp/cloud-sdk.log 2>&1 || true
echo "sdk.dir=$sdk" >local.properties

mkdir -p ~/.gradle/init.d
cat >~/.gradle/init.d/maven-mirror.gradle <<'GRADLE'
settingsEvaluated { s ->
    def swap = { repos -> repos.all { r ->
        if (r instanceof MavenArtifactRepository && r.url.host == 'repo.maven.apache.org') r.url = uri('https://maven-central.storage-download.googleapis.com/maven2/')
    } }
    swap(s.pluginManagement.repositories)
    swap(s.dependencyResolutionManagement.repositories)
}
GRADLE
