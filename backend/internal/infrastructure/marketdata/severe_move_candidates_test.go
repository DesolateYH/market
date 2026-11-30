package marketdata

import "testing"

func TestParseSevereMoveCandidates(t *testing.T) {
	body := []byte(`{"data":{"total":1642,"diff":[
		{"f12":"002771","f14":"真视通"},
		{"f12":"../x","f14":"坏代码"},
		{"f12":"002579","f14":"中京电子"}]}}`)
	got, err := parseSevereMoveCandidates(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Code != "002771" || got[1].Name != "中京电子" {
		t.Fatalf("got %+v", got)
	}
}

// An empty board is an upstream failure, not "nothing is near the line".
func TestParseSevereMoveCandidatesEmptyIsAnError(t *testing.T) {
	for _, body := range []string{`{"data":null}`, `{"data":{"diff":[]}}`, `not json`} {
		if _, err := parseSevereMoveCandidates([]byte(body)); err == nil {
			t.Errorf("%s: expected an error", body)
		}
	}
}
