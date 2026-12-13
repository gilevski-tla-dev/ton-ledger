package wallet

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	zero := "0:" + strings.Repeat("0", 64)
	if crc16([]byte("123456789")) != 0x31c3 {
		t.Fatal("CRC check vector failed")
	}
	friendly := func(tag, wc byte, enc *base64.Encoding) string {
		b := make([]byte, 36)
		b[0], b[1] = tag, wc
		for i := 2; i < 34; i++ {
			b[i] = 0xff
		}
		binary.BigEndian.PutUint16(b[34:], crc16(b[:34]))
		return enc.EncodeToString(b)
	}
	master := "-1:" + strings.Repeat("f", 64)
	for s, want := range map[string]string{
		"EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c": zero,
		"UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ": zero,
		" " + zero + " ":                           zero,
		strings.ToUpper(master):                    master,
		friendly(0x11, 255, base64.RawStdEncoding): master,
		friendly(0x51, 255, base64.RawURLEncoding): master,
	} {
		got, err := Normalize(s)
		if err != nil || got != want {
			t.Errorf("%q => %q, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "seed words", zero[2:], "1:" + zero[2:], zero + "1", zero[1:], zero[:65] + "x",
		"EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9d",
		friendly(0x91, 0, base64.RawStdEncoding), friendly(0xd1, 0, base64.RawStdEncoding),
		friendly(0x11, 1, base64.RawStdEncoding), friendly(0x21, 0, base64.RawStdEncoding),
		strings.Replace(friendly(0x11, 255, base64.RawStdEncoding), "/", "_", 1),
	} {
		if _, err := Normalize(s); err != ErrAddress {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestDisplayAddress(t *testing.T) {
	const hash = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	for raw, want := range map[string]string{
		"0:" + hash:  "UQAAAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eH0Bm",
		"-1:" + hash: "Uf8AAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eH78u",
	} {
		item := Wallet{Address: raw}
		got := item.DisplayAddress()
		if got != want {
			t.Errorf("display address = %q, want %q", got, want)
		}
		if key, err := Normalize(got); err != nil || key != raw {
			t.Errorf("round trip = %q, %v", key, err)
		}
	}
	if got := (Wallet{Address: "1:" + hash}).DisplayAddress(); got != "—" {
		t.Errorf("invalid workchain produced %q", got)
	}
}

func TestDisplayMasterAddress(t *testing.T) {
	const hash = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	for raw, want := range map[string]string{
		"0:" + hash:  "EQAAAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHx2j",
		"-1:" + hash: "Ef8AAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eH-Lr",
	} {
		got := (Jetton{Master: raw}).DisplayMasterAddress()
		if got != want {
			t.Errorf("master address = %q, want %q", got, want)
		}
		if key, err := Normalize(got); err != nil || key != raw {
			t.Errorf("master round trip = %q, %v", key, err)
		}
	}
	if got := (Jetton{Master: "invalid"}).DisplayMasterAddress(); got != "—" {
		t.Errorf("invalid master produced %q", got)
	}
}

func TestLabel(t *testing.T) {
	name := strings.Repeat("Я", 40)
	if got, err := Label(" " + name + " "); err != nil || got != name {
		t.Fatal("valid label rejected")
	}
	for _, s := range []string{" ", name + "a", "a\nb", "a\u202eb", "a\x00b", "\xff"} {
		if _, err := Label(s); err != ErrLabel {
			t.Errorf("accepted %q", s)
		}
	}
}
