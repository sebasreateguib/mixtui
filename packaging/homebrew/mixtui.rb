class Mixtui < Formula
  desc "Terminal player for Apple Music, YouTube and internet radio"
  homepage "https://github.com/sebasreateguib/mixtui"
  url "https://github.com/sebasreateguib/mixtui/archive/refs/tags/v0.3.0.tar.gz"
  sha256 "b928283e6d93d97b46259b47c319b5a7360bf84d592d78471739ba8baa2fdc7d"
  license "MIT"

  depends_on "go" => :build
  depends_on "cava"
  depends_on "ffmpeg"
  depends_on macos: :sonoma
  depends_on "yt-dlp"

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}")
    prefix.install "THIRD_PARTY_LICENSES"
  end

  def caveats
    <<~EOS
      On first use macOS asks to let your terminal control Music and, for the
      visualizer (macOS 14.2 or later), record system audio. Both can be changed in
      System Settings > Privacy & Security.

      The Super DJ needs Claude Code or Codex, installed and logged in.
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/mixtui --version")
  end
end
