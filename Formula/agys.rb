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
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.23/agys-darwin-arm64.tar.gz"
      sha256 "795ec2f82aa9bf8a07b6a787a6f7a972a71504ddccbe01b48b989d0deccec9b2"
    end
    on_intel do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.23/agys-darwin-amd64.tar.gz"
      sha256 "5022db54135878d09e20c2042378bb1a6f8ffb9a8a96a9b877964b1705256b6f"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.23/agys-linux-arm64.tar.gz"
      sha256 "413faf50158c91ef49a8a8c4390f24738c6b91f85352a7066b2a58425338e502"
    end
    on_intel do
      url "https://github.com/chavisnguyen/agys/releases/download/v1.0.23/agys-linux-amd64.tar.gz"
      sha256 "0b65fb069239b90ce54bbeda3cc173eb4deb0acec4c40b2093aaf3fc7d053c79"
    end
  end

  def install
    bin.install "agys"
  end

  test do
    assert_match "v#{version}", shell_output("#{bin}/agys version")
  end
end
