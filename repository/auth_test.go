package repository

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/utilitywarehouse/git-mirror/giturl"
)

func newAuthTestRepo(t *testing.T, remote string, auth Auth) *Repository {
	t.Helper()

	normalised := giturl.NormaliseURL(remote)
	u, err := giturl.Parse(normalised)
	if err != nil {
		t.Fatalf("unable to parse test remote: %v", err)
	}
	return &Repository{
		remote: normalised,
		gitURL: u,
		dir:    t.TempDir(),
		auth:   &auth,
		log:    slog.Default(),
	}
}

func runAskpass(t *testing.T, envs []string, prompt string) (string, error) {
	t.Helper()

	var askpass string
	scriptEnv := make([]string, 0, len(envs))
	for _, env := range envs {
		if path, ok := strings.CutPrefix(env, "GIT_ASKPASS="); ok {
			askpass = path
			continue
		}
		scriptEnv = append(scriptEnv, env)
	}
	if askpass == "" {
		t.Fatal("GIT_ASKPASS not found in auth env")
	}

	cmd := exec.Command(askpass, prompt)
	cmd.Env = scriptEnv
	out, err := cmd.CombinedOutput()
	return strings.TrimSuffix(string(out), "\n"), err
}

func TestAuthEnvTokenFile(t *testing.T) {
	tokenPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenPath, []byte("token-one\n"), 0600); err != nil {
		t.Fatalf("unable to write token file: %v", err)
	}

	// Config auth must be ignored when the token file is present.
	r := newAuthTestRepo(t, "https://github.com/utilitywarehouse/system-alerts.git", Auth{
		PasswordFile:            tokenPath,
		Username:                "config-user",
		Password:                "config-password",
		GithubAppID:             "123",
		GithubAppInstallationID: "456",
		GithubAppPrivateKeyPath: "/tmp/key.pem",
	})
	envs := r.authEnv(context.Background())

	want := []string{
		"GIT_ASKPASS=" + filepath.Join(r.dir, "git-mirror-creds-loader.sh"),
		"REPO_USERNAME=x-access-token",
		"REPO_PASSWORD=token-one",
	}
	if diff := cmp.Diff(want, envs); diff != "" {
		t.Fatalf("authEnv() mismatch (-want +got):\n%s", diff)
	}

	if got, err := runAskpass(t, envs, "Username for 'https://github.com': "); err != nil || got != "x-access-token" {
		t.Fatalf("askpass username = %q, err = %v; want x-access-token", got, err)
	}
	if got, err := runAskpass(t, envs, "Password for 'https://x-access-token@github.com': "); err != nil || got != "token-one" {
		t.Fatalf("askpass password = %q, err = %v; want token-one", got, err)
	}
}

func TestAuthEnvTokenFileRotation(t *testing.T) {
	tokenPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenPath, []byte("token-one\n"), 0600); err != nil {
		t.Fatalf("unable to write token file: %v", err)
	}

	r := newAuthTestRepo(t, "https://github.com/utilitywarehouse/system-alerts.git", Auth{PasswordFile: tokenPath})
	envs := r.authEnv(context.Background())
	if got, err := runAskpass(t, envs, "Password for 'https://x-access-token@github.com': "); err != nil || got != "token-one" {
		t.Fatalf("askpass password = %q, err = %v; want token-one", got, err)
	}

	if err := os.WriteFile(tokenPath, []byte("token-two\n"), 0600); err != nil {
		t.Fatalf("unable to replace token file: %v", err)
	}
	envs = r.authEnv(context.Background())
	if got, err := runAskpass(t, envs, "Password for 'https://x-access-token@github.com': "); err != nil || got != "token-two" {
		t.Fatalf("askpass password after rotation = %q, err = %v; want token-two", got, err)
	}
}

func TestAuthEnvConfigPassword(t *testing.T) {
	r := newAuthTestRepo(t, "https://github.com/utilitywarehouse/system-alerts.git", Auth{
		Username: "bob",
		Password: "secret",
	})
	envs := r.authEnv(context.Background())
	want := []string{
		"GIT_ASKPASS=" + filepath.Join(r.dir, "git-mirror-creds-loader.sh"),
		"REPO_USERNAME=bob",
		"REPO_PASSWORD=secret",
	}
	if diff := cmp.Diff(want, envs); diff != "" {
		t.Fatalf("authEnv() mismatch (-want +got):\n%s", diff)
	}
	if got, err := runAskpass(t, envs, "Password for 'https://bob@github.com': "); err != nil || got != "secret" {
		t.Fatalf("askpass password = %q, err = %v; want secret", got, err)
	}
}

func TestAuthEnvPasswordOnly(t *testing.T) {
	r := newAuthTestRepo(t, "https://github.com/utilitywarehouse/system-alerts.git", Auth{
		Password: "secret",
	})
	envs := r.authEnv(context.Background())
	want := []string{
		"GIT_ASKPASS=" + filepath.Join(r.dir, "git-mirror-creds-loader.sh"),
		"REPO_USERNAME=x-access-token",
		"REPO_PASSWORD=secret",
	}
	if diff := cmp.Diff(want, envs); diff != "" {
		t.Fatalf("authEnv() mismatch (-want +got):\n%s", diff)
	}
}

func TestAuthEnvSSHIgnoresTokenFile(t *testing.T) {
	r := newAuthTestRepo(t, "git@github.com:utilitywarehouse/system-alerts.git", Auth{
		PasswordFile:      filepath.Join(t.TempDir(), "missing-token"),
		SSHKeyPath:        "/path/to/key",
		SSHKnownHostsPath: "/path/to/known_hosts",
	})
	envs := r.authEnv(context.Background())
	want := []string{r.gitSSHCommand()}
	if diff := cmp.Diff(want, envs); diff != "" {
		t.Fatalf("authEnv() mismatch (-want +got):\n%s", diff)
	}
}
