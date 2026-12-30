class Omtp < Formula
  desc "Manage Android files over MTP from the terminal"
  homepage "https://github.com/th3r-dev/openMTP-CLI"
  url "https://github.com/th3r-dev/openMTP-CLI/archive/refs/tags/omtp-v0.1.0.tar.gz"
  sha256 "7faa183e636961172b69a9611e6834eceda63bdbb9c0436e0914f68111da290e"
  version "0.1.0"
  license "MIT"

  depends_on "go" => :build
  depends_on "pkgconf" => :build
  depends_on "libusb"
  depends_on :macos

  def install
    cd "ffi/kalam/native" do
      system "go", "build", *std_go_args(ldflags: "-s -w"), "./cli"
    end
  end

  test do
    assert_match "omtp [--storage N]", shell_output("#{bin}/omtp 2>&1", 2)
  end
end
