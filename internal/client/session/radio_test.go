package session

import (
	"bytes"
	"strings"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
)

func TestTellPreservesLiteralBodyAndEscapesControlCharacters(t *testing.T) {
	req := new(pb.RadioRequest)
	if err := parseRadio(req, "tell", "", []string{"Lazor,Nike;  At 12,24; /go\x1b[2J"}); err != nil {
		t.Fatal(err)
	}
	if req.Message != "  At 12,24; /go\x1b[2J" || len(req.Recipients) != 2 {
		t.Fatal("TELL text or address changed")
	}
	var out bytes.Buffer
	if err := formatRadioEvent(&out, &pb.RadioEvent{Kind: pb.RadioEvent_MESSAGE, SenderShipName: "Lazor", Message: req.Message}); err != nil {
		t.Fatal(err)
	}
	if text := out.String(); strings.ContainsRune(text, '\x1b') || !strings.Contains(text, "At 12,24; /go") || !strings.Contains(text, "\\x1b") {
		t.Fatal("message was not escaped for the terminal")
	}
}
