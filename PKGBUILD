# Local checkout package: makepkg -si. Preparation runs as the invoking user.
pkgname=wayland-upwork-adapter
pkgver=0.1.0
pkgrel=6
pkgdesc='Experimental Portal/PipeWire screenshot adapter for reviewed Upwork builds'
arch=('x86_64')
license=('MIT')
url='https://github.com/vasilsemuk/wayland-upwork-adapter'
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
  make public-check
  make check
}

package() {
  cd "$startdir"
  make install PREFIX=/usr DESTDIR="$pkgdir"
}
