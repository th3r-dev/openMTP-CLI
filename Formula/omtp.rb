class Omtp < Formula
  desc "Manage Android files over MTP from the terminal"
  homepage "https://github.com/th3r-dev/openMTP-CLI"
  url "https://github.com/th3r-dev/openMTP-CLI/archive/refs/tags/omtp-v0.1.2.tar.gz"
  sha256 "d60d80274c9c41cc9dd27bcd6ee86294ffecbd22fa973e4807d26f66ba6ac825"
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
