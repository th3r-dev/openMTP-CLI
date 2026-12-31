class Omtp < Formula
  desc "Manage Android files over MTP from the terminal"
  homepage "https://github.com/th3r-dev/openMTP-CLI"
  url "https://github.com/th3r-dev/openMTP-CLI/archive/refs/tags/omtp-v0.1.3.tar.gz"
  sha256 "a2ad315842eac3c4d5a65d9ffca42f849c0a3b0ebaa2bd1863960f0538787e17"
  license "MIT"

  depends_on "go" => :build
  depends_on "pkgconf" => :build
  depends_on "libusb"
  depends_on :macos

  def install
    cd "ffi/kalam/native" do
      system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}"), "./cli"
    end
  end

  test do
    assert_match "omtp [--storage N] <command>", shell_output("#{bin}/omtp -h")
    assert_match "omtp    #{version}", shell_output("#{bin}/omtp -v")
  end
end
