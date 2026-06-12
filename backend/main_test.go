package main

import (
	"reflect"
	"testing"
)

func TestAllowedOriginsFromEnvDefaultsToLocalhostAndLoopback(t *testing.T) {
	got := allowedOriginsFromEnv("")
	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowedOriginsFromEnv default = %+v, want %+v", got, want)
	}
}

func TestAllowedOriginsFromEnvTrimsEntries(t *testing.T) {
	got := allowedOriginsFromEnv(" http://localhost:5173, http://127.0.0.1:5173 ,,")
	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowedOriginsFromEnv trim = %+v, want %+v", got, want)
	}
}
