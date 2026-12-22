package syncer

import "testing"

func TestParse(t *testing.T) {
	moved, detail := parse("x\nErr 1/50: Host1 failure: Error login on [h]\nMessages transferred                    : 12 \nDetected 1 errors\n")
	if moved != 12 || detail != "Host1 failure: Error login on [h]" {
		t.Fatal(moved, detail)
	}
}
