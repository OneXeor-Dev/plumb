#!/usr/bin/env bash
# Prints the Homebrew formula for a released version, with the checksums
# published on its GitHub release. Usage: scripts/tap-formula.sh 0.4.0
set -euo pipefail
v="${1:?version, e.g. 0.4.0}"
base="https://github.com/OneXeor-Dev/plumb/releases/download/v$v"
sums=$(curl -fsSL "$base/checksums.txt")
sha() { echo "$sums" | awk -v f="plumb_${v}_$1.tar.gz" '$2 == f {print $1}' | grep .; }
cat <<RUBY
class Plumb < Formula
  desc "Keep mobile UI code true to a Figma design"
  homepage "https://github.com/OneXeor-Dev/plumb"
  version "$v"
  license "MIT"

  on_macos do
    on_arm do
      url "$base/plumb_${v}_darwin_arm64.tar.gz"
      sha256 "$(sha darwin_arm64)"
    end
    on_intel do
      url "$base/plumb_${v}_darwin_amd64.tar.gz"
      sha256 "$(sha darwin_amd64)"
    end
  end

  on_linux do
    on_arm do
      url "$base/plumb_${v}_linux_arm64.tar.gz"
      sha256 "$(sha linux_arm64)"
    end
    on_intel do
      url "$base/plumb_${v}_linux_amd64.tar.gz"
      sha256 "$(sha linux_amd64)"
    end
  end

  def install
    bin.install "plumb"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/plumb version")
  end
end
RUBY
