class Agys < Formula
  desc "Switch and auto-failover between Antigravity (AGY) accounts"
  homepage "https://github.com/chavisnguyen/agys"
  license "MIT"

  # NOTE: `url`/`sha256` below are rewritten on every published Release by
  # the "Release assets" workflow (.github/workflows/release.yml). Do not edit
  # by hand. (`version` is inferred from the tag in the URL.)
  livecheck do
    url :homepage
    strategy :github_latest
  end

  on_macos do
    on_arm do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.24/agys-darwin-arm64.tar.gz"
      sha256 "64a63731839fc325b891c3c75ba6d3375ea9e283d7719eecc0782c091f0f2523"
    end
    on_intel do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.24/agys-darwin-amd64.tar.gz"
      sha256 "4f042a1063b28de58a90fd2140957aed02a087b40287c95d9d6258d5bebce6d5"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.24/agys-linux-arm64.tar.gz"
      sha256 "bc1491117ff1a54d0b7da3ca66d4326ed28dff2f7aa76c634d586fc5602c9bc8"
    end
    on_intel do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.24/agys-linux-amd64.tar.gz"
      sha256 "044dae76ceef8383206cdd05ceb8b3e5d723d4e4fb08445b559c0a87fcdfc7d7"
    end
  end

  def install
    bin.install "agys"
  end

  test do
    assert_match "v#{version}", shell_output("#{bin}/agys version")
  end
end
