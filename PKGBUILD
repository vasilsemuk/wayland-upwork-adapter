# Local checkout package: makepkg -si. Preparation runs as the invoking user.
pkgname=wayland-upwork-adapter
pkgver=0.1.0
pkgrel=4
pkgdesc='Experimental Portal/PipeWire screenshot adapter for reviewed Upwork builds'
arch=('x86_64')
license=('MIT')
depends=('nodejs' 'bubblewrap' 'dbus' 'gstreamer' 'gst-plugin-pipewire'
         'gst-plugins-good' 'gst-plugins-base-libs' 'xdg-utils'
         'pipewire' 'wireplumber' 'xdg-desktop-portal' 'xdg-desktop-portal-hyprland')
optdepends=('xdg-desktop-portal-gtk: desktop OpenURI and other portal implementations')
makedepends=('go' 'make')
source=()

build() {
  cd "$startdir"
  make all
}

check() {
  cd "$startdir"
  make check
}

package() {
  cd "$startdir"
  make install PREFIX=/usr DESTDIR="$pkgdir"
  install -Dm644 LICENSE "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
  install -Dm644 README.md "$pkgdir/usr/share/doc/$pkgname/README.md"
  install -dm755 "$pkgdir/usr/share/doc/$pkgname/docs"
  install -m644 docs/*.md "$pkgdir/usr/share/doc/$pkgname/docs/"
}
