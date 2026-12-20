package hyprland

import "testing"

func TestInvalidSignature(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "../escape")
	if _, e := hyprSocket(".socket.sock"); e == nil {
		t.Fatal("accepted invalid signature")
	}
}
