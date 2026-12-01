package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSwitchProfileByNameDoesNotOverwriteMismatchedAccount(t *testing.T) {
	t.Setenv("AGYS_SKIP_KEYCHAIN", "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := ensureDirs(); err != nil {
		t.Fatal(err)
	}
	paths := getPaths()

	onecraftPath := filepath.Join(paths.ProfilesDir, "onecraft.json")
	chavisPath := filepath.Join(paths.ProfilesDir, "chavisngn.json")
	writeSampleProfile(t, onecraftPath, "onecraftsoft@gmail.com", "acc-onecraft", "ref-onecraft")
	writeSampleProfile(t, chavisPath, "chavisngn@gmail.com", "acc-chavis", "ref-chavis")

	// Simulate .current still pointing to onecraft while active token belongs to an unsaved account.
	if err := os.WriteFile(paths.CurrentFile, []byte("onecraft"), 0600); err != nil {
		t.Fatal(err)
	}
	writeSampleProfile(t, paths.TokenPath, "chavisngn2@gmail.com", "acc-other", "ref-other")

	// getAllProfiles must NOT mark onecraft as active when live credentials belong to chavisngn2@gmail.com.
	profiles, err := getAllProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		if p.IsActive {
			t.Fatalf("expected no saved profile to be active for unsaved credentials, got %q", p.ProfileName)
		}
	}

	// Switching to chavisngn must NOT overwrite onecraft.json with chavisngn2@gmail.com.
	if err := switchProfileByName("chavisngn"); err != nil {
		t.Fatal(err)
	}

	info, err := readTokenInfo(onecraftPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Email != "onecraftsoft@gmail.com" || info.RefreshToken != "ref-onecraft" {
		t.Fatalf("onecraft.json was overwritten: got email=%q refresh=%q", info.Email, info.RefreshToken)
	}
}

func TestSwitchProfileByNameSyncsMatchingAccountRefresh(t *testing.T) {
	t.Setenv("AGYS_SKIP_KEYCHAIN", "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := ensureDirs(); err != nil {
		t.Fatal(err)
	}
	paths := getPaths()

	workPath := filepath.Join(paths.ProfilesDir, "work.json")
	personalPath := filepath.Join(paths.ProfilesDir, "personal.json")
	writeSampleProfile(t, workPath, "work@company.com", "acc-work-old", "ref-work")
	writeSampleProfile(t, personalPath, "me@gmail.com", "acc-personal", "ref-personal")

	if err := os.WriteFile(paths.CurrentFile, []byte("work"), 0600); err != nil {
		t.Fatal(err)
	}
	writeSampleProfile(t, paths.TokenPath, "work@company.com", "acc-work-refreshed", "ref-work")

	if err := switchProfileByName("personal"); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(workPath)
	if err != nil {
		t.Fatal(err)
	}
	var tf OAuthTokenFile
	if err := json.Unmarshal(raw, &tf); err != nil {
		t.Fatal(err)
	}
	if tf.Token.AccessToken != "acc-work-refreshed" {
		t.Fatalf("expected refreshed access_token to sync back to work.json, got %q", tf.Token.AccessToken)
	}
}

func TestSyncActiveTokenToSavedProfileRejectsMismatch(t *testing.T) {
	t.Setenv("AGYS_SKIP_KEYCHAIN", "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := ensureDirs(); err != nil {
		t.Fatal(err)
	}
	paths := getPaths()

	onecraftPath := filepath.Join(paths.ProfilesDir, "onecraft.json")
	writeSampleProfile(t, onecraftPath, "onecraftsoft@gmail.com", "acc-onecraft", "ref-onecraft")
	if err := os.WriteFile(paths.CurrentFile, []byte("onecraft"), 0600); err != nil {
		t.Fatal(err)
	}
	writeSampleProfile(t, paths.TokenPath, "other@gmail.com", "acc-other", "ref-other")

	syncActiveTokenToSavedProfile()

	info, err := readTokenInfo(onecraftPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Email != "onecraftsoft@gmail.com" {
		t.Fatalf("expected onecraft.json email to remain onecraftsoft@gmail.com, got %q", info.Email)
	}
}
