package domain

import "testing"

func TestLoginEventTypeValues(t *testing.T) {
	cases := map[LoginEventType]string{
		LoginSuccess: "login_success",
		LoginFailure: "login_failure",
		Logout:       "logout",
	}
	for got, want := range cases {
		if string(got) != want {
			t.Fatalf("LoginEventType = %q, want %q", got, want)
		}
	}
}
