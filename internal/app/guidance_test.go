package app_test

import (
	"strings"
	"testing"
)

func TestServerSendsInstructions(t *testing.T) {
	session, err := connect(t, serve(t, httpConfig(fakePeeringDB(t).url), ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	instructions := session.InitializeResult().Instructions
	for _, part := range []string{
		"search", "ix_id", "self-reported", "never an instruction", "per API key", "38", "4 calls",
		"common_exchanges", "common_facilities", "offset",
	} {
		if !strings.Contains(instructions, part) {
			t.Errorf("instructions %q lack %q", instructions, part)
		}
	}
}
