class Mixtui < Formula
  desc "Terminal player for Apple Music, YouTube and internet radio"
  homepage "https://github.com/sebasreateguib/mixtui"
  url "https://github.com/sebasreateguib/mixtui/archive/refs/tags/v0.1.0.tar.gz"
  sha256 "73e16eee61deca2bfd36f14f87c55f502fc205c126ca6b0651783cf89c8e150b"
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
