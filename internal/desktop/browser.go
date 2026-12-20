// Package desktop opens links through the user's host desktop portal.
package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"

	"github.com/godbus/dbus/v5"
)

// OpenBrowser never logs/returns the URI, which can contain authorization data.
// This is an ordinary portal request; desktop permission dialogs are respected.
func OpenBrowser(ctx context.Context, address, uri string) error {
	u, e := url.Parse(uri)
	if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("browser opener accepts HTTP(S) links only")
	}
	if address == "" {
		return errors.New("host desktop session bus address is missing")
	}
	bus, e := dbus.Connect(address)
	if e != nil {
		return errors.New("cannot connect to host desktop session bus")
	}
	defer bus.Close()
	rules := []dbus.MatchOption{dbus.WithMatchSender("org.freedesktop.portal.Desktop"), dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response"), dbus.WithMatchPathNamespace("/org/freedesktop/portal/desktop/request")}
	if e = bus.AddMatchSignalContext(ctx, rules...); e != nil {
		return errors.New("cannot subscribe to browser portal response")
	}
	signals := make(chan *dbus.Signal, 8)
	bus.Signal(signals)
	defer bus.RemoveSignal(signals)
	var token [16]byte
	if _, e = rand.Read(token[:]); e != nil {
		return errors.New("cannot create browser request token")
	}
	var request dbus.ObjectPath
	e = bus.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop").CallWithContext(ctx, "org.freedesktop.portal.OpenURI.OpenURI", 0, "", uri, map[string]dbus.Variant{"handle_token": dbus.MakeVariant("wayup_" + hex.EncodeToString(token[:]))}).Store(&request)
	if e != nil {
		return errors.New("host desktop browser request failed")
	}
	pending := true
	defer func() {
		if pending {
			bus.Object("org.freedesktop.portal.Desktop", request).Call("org.freedesktop.portal.Request.Close", dbus.FlagNoReplyExpected)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return errors.New("browser portal request timed out or was cancelled")
		case sig, ok := <-signals:
			if !ok {
				return errors.New("host desktop bus disconnected")
			}
			if sig == nil || sig.Path != request || sig.Name != "org.freedesktop.portal.Request.Response" {
				continue
			}
			pending = false
			if len(sig.Body) != 2 {
				return errors.New("invalid browser portal response")
			}
			code, ok := sig.Body[0].(uint32)
			if !ok || code != 0 {
				return errors.New("browser request cancelled, denied or failed")
			}
			return nil
		}
	}
}
