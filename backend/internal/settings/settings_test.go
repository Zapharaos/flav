package settings

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/spf13/viper"
)

type memory struct {
	values map[string][]byte
	err    error
}

func (m memory) Get(key string, out any) (bool, error) {
	if raw, ok := m.values[key]; ok && m.err == nil {
		return true, json.Unmarshal(raw, out)
	}
	return false, m.err
}

func (m memory) Set(key string, value any) (err error) {
	m.values[key], err = json.Marshal(value)
	return err
}

func TestSignupPrecedence(t *testing.T) {
	store := memory{values: map[string][]byte{}}
	t.Cleanup(ReplaceGlobals(store))
	check := func(step string, want Signup, sso error) {
		t.Helper()
		if got, err := GetSignup(); err != nil || got != want {
			t.Errorf("%s: %+v err=%v, want %+v", step, got, err, want)
		}
		if err := CheckSSOSignup(); !errors.Is(err, sso) {
			t.Errorf("%s: SSO %v, want %v", step, err, sso)
		}
	}

	viper.Set("auth.registration.enabled", true)
	check("nothing stored", Signup{Enabled: true}, nil)
	_ = SetSignup(false)
	check("closed by an administrator", Signup{}, ErrSignupDisabled)

	viper.Set("auth.registration.enabled", false)
	check("closed by the configuration", Signup{Locked: true}, nil)
	if err := SetSignup(true); !errors.Is(err, ErrSignupLocked) {
		t.Errorf("changed while locked: %v", err)
	}

	viper.Set("auth.registration.enabled", true)
	t.Cleanup(ReplaceGlobals(memory{err: errors.New("down")}))
	if got, err := GetSignup(); got.Enabled || err == nil {
		t.Errorf("database down: %+v err=%v, want closed", got, err)
	}
}
