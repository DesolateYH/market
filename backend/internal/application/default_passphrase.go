package application

import (
	"context"
	"encoding/json"

	"golang.org/x/crypto/bcrypt"
)

// defaultPassphraseFlag records whether the bootstrap admin is still using the
// passphrase the app printed into its own logs at first boot.
const defaultPassphraseFlag = "admin_default_passphrase"

// DetectDefaultPassphrase records, once, whether the bootstrap admin still uses
// the default passphrase.
//
// It exists because the app never mentioned this anywhere. The default is a
// constant in the source and gets logged at first boot, so a deployment reachable
// over plain HTTP on a public IP — which this one is — is open to anyone who has
// read the README. The only thing standing between that and the account is the
// operator remembering, unprompted, months later.
//
// The check is a bcrypt compare, which is deliberately slow, so it runs once at
// startup and the answer is stored. It runs even when the flag is already set to
// true so that a passphrase changed outside the app (a restored backup, a direct
// database edit) cannot leave the warning up forever; the false case is left
// alone, because clearing it is ChangePassphrase's job and re-deriving it here
// every boot would cost a bcrypt for nothing.
func DetectDefaultPassphrase(ctx context.Context, users UserStore, flags FlagStore, defaultPassphrase string) error {
	raw, found, err := flags.Get(ctx, defaultPassphraseFlag)
	if err != nil {
		return err
	}
	if found {
		var stillDefault bool
		if json.Unmarshal(raw, &stillDefault) == nil && !stillDefault {
			return nil
		}
	}

	admin, found, err := users.GetByID(ctx, BootstrapAdminID)
	if err != nil {
		return err
	}
	stillDefault := found && bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(defaultPassphrase)) == nil
	value, _ := json.Marshal(stillDefault)
	return flags.Set(ctx, defaultPassphraseFlag, value)
}

// UsingDefaultPassphrase reports the stored answer. A missing or unreadable flag
// answers false: an unproven warning about a weak credential would be noise, and
// the boot-time detection is what makes it provable.
func UsingDefaultPassphrase(ctx context.Context, flags FlagStore) bool {
	raw, found, err := flags.Get(ctx, defaultPassphraseFlag)
	if err != nil || !found {
		return false
	}
	var stillDefault bool
	return json.Unmarshal(raw, &stillDefault) == nil && stillDefault
}

// ClearDefaultPassphraseFlag is called once the bootstrap admin changes their
// passphrase, so the warning goes away without waiting for a restart.
func ClearDefaultPassphraseFlag(ctx context.Context, flags FlagStore, userID string) error {
	if userID != BootstrapAdminID {
		return nil
	}
	value, _ := json.Marshal(false)
	return flags.Set(ctx, defaultPassphraseFlag, value)
}
