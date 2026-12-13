package i18n

import "testing"

func TestLanguages(t *testing.T) {
	en, ru := For(English), For(Russian)
	if For("") != en || For("unknown") != en {
		t.Fatal("expected English fallback")
	}
	if en.SwitchTo != Russian || ru.SwitchTo != English || en.SwitchLabel != "Русский" || ru.SwitchLabel != "English" {
		t.Fatal("incorrect language switch")
	}
	for _, m := range []Messages{en, ru} {
		if m.Welcome == "" || m.Help == "" || m.HelpButton == "" || m.Source == "" || m.Back == "" {
			t.Fatal("missing menu translation")
		}
	}
}
