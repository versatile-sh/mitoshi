package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/backup"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const nowhere = "postgres://mitoshi:of-this-test@127.0.0.1:1/mitoshi"

type deafWriter struct{}

func (deafWriter) Write([]byte) (int, error) { return 0, errors.New("nobody listens") }

func backupOf(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "backup-monday")
	raw, err := json.Marshal(backup.Manifest{
		Format: backup.ManifestFormat, CreatedAt: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC), Binary: "v1.2.3", Dump: "db.dump", DumpSHA256: "of another file", Schema: []string{"0001_init"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string][]byte{"manifest.json": raw, "db.dump": []byte("not a dump")} {
		if err := os.WriteFile(filepath.Join(dir, name), text, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestARestoreBeginsWithWhatItWillDo(t *testing.T) {
	const (
		access   = "  - bring back the access of that time, also what was taken away since: people of the directory, bindings, linked GitHub accounts\n"
		sessions = "  - end every session: everybody signs in once more\n"
		tokens   = "  - keep the API tokens: one that was revoked since works again (--revoke-tokens revokes them all)\n"
		note     = "  - write database.restore into every chain of the audit log\n"
	)
	from := backupOf(t)
	for name, tc := range map[string]struct {
		flags []string
		want  string
	}{
		"a backup": {
			flags: []string{"--from", from},
			want:  "mitoshi: this brings the database mitoshi on 127.0.0.1:1 back to its state of 2026-03-04T05:06:07Z. It will:\n" + access + sessions + tokens + note,
		},
		"a backup over what is there": {
			flags: []string{"--from", from, "--clean", "--revoke-tokens"},
			want:  "mitoshi: this brings the database mitoshi on 127.0.0.1:1 back to its state of 2026-03-04T05:06:07Z. It will:\n  - delete what is in that database now\n" + access + sessions + "  - revoke every API token\n" + note,
		},
		"one dump": {
			flags: []string{"--from", filepath.Join(from, "db.dump"), "--keep-sessions"},
			want:  "mitoshi: this brings the database mitoshi on 127.0.0.1:1 back to the state in db.dump. It will:\n" + access + "  - keep the sessions: whoever was signed in at that time is signed in again, also somebody who lost the access since\n" + tokens + note,
		},
		"in place": {
			flags: []string{"--in-place"},
			want:  "mitoshi: this makes the database mitoshi on 127.0.0.1:1 ready for a server, after it was brought back from a backup. It will:\n" + sessions + tokens + note,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out, problems bytes.Buffer
			if code := MainRestore(t.Context(), append([]string{"--store", nowhere}, tc.flags...), &out, &problems); code != 1 {
				t.Fatalf("ended with %d: %s", code, problems.String())
			}
			if out.String() != tc.want {
				t.Errorf("said\n%s\nwant\n%s", out.String(), tc.want)
			}
			problems.Reset()
			if code := MainRestore(t.Context(), append([]string{"--store", nowhere}, tc.flags...), deafWriter{}, &problems); code != 1 || !strings.Contains(problems.String(), "nothing was changed, because it could not be said what this will do: nobody listens") {
				t.Errorf("with nobody who hears it: %d, %s", code, problems.String())
			}
		})
	}
}

func TestInPlaceTakesTheDatabaseAsItIs(t *testing.T) {
	for _, flags := range [][]string{{"--from", "backup-monday"}, {"--clean"}, {"--blobs", "logs"}, {"--admin-store", nowhere}} {
		var out, problems bytes.Buffer
		if code := MainRestore(t.Context(), append([]string{"--in-place", "--store", nowhere}, flags...), &out, &problems); code != 2 || !strings.Contains(problems.String(), "--in-place takes the database as it is") {
			t.Errorf("%v: %d, %s", flags, code, problems.String())
		}
	}
	t.Setenv(migrateDSNEnv, "")
	for want, flags := range map[string][]string{
		"it needs --config <file> or --store <DSN>.":                                    {"--in-place"},
		"it needs --from <folder> or --in-place.":                                       {"--store", nowhere},
		"it needs --from <folder> or --in-place, and --config <file> or --store <DSN>.": nil,
	} {
		var out, problems bytes.Buffer
		if code := MainRestore(t.Context(), flags, &out, &problems); code != 2 || !strings.Contains(problems.String(), want) {
			t.Errorf("%v: %d, %s", flags, code, problems.String())
		}
	}
}

func TestTheEndOfARestoreNamesTheAccessThatCameBack(t *testing.T) {
	until := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	token := func(name, kind, owner string) model.APIToken {
		return model.APIToken{Name: name, OwnerKind: kind, Owner: owner, ExpiresAt: until}
	}
	sum := backup.Summary{
		Source: backup.Source{Manifest: backup.Manifest{Dump: "db.dump", CreatedAt: until, Binary: "v1.2.3", Schema: []string{"0001_init", "0041_server_beat"}}},
		Rows:   map[string]int64{"runs": 2, "audit": 3},
		Chains: []store.ChainStatus{{Tenant: "_system", OK: true, Entries: 1, Head: "c3"}, {Tenant: "acme", OK: true, Entries: 2, Head: "b2"}},
	}
	for name, tc := range map[string]struct {
		back        store.Settled
		kept        bool
		says, never []string
	}{
		"nobody had access": {
			says: []string{
				"\n  0 sessions ended: everybody signs in once more\nWhat was changed after the backup is gone, and what was taken away since is back. Before you let people in:\n  1. Compare each head in the backup",
				"\n  2. Read the page Access", "\n  3. Erase again who was erased after the backup.\n",
			},
			never: []string{"API token", "synchronization", "last sign of life", "head in the backup:", "blobs"},
		},
		"one of each": {
			back: store.Settled{
				Until: until, Heads: map[string]store.AuditHead{"acme": {Seq: 1, Hash: "a1"}}, Sessions: 1, People: 1,
				Tokens: []model.APIToken{token("deploy\x1b[2J", model.OwnerUser, "ali\u202ece")},
			},
			says: []string{
				"\n  its last sign of life: 2026-12-31T08:00:00Z\n", "\n  audit chain acme: 2 rows, ok\n    head in the backup: a1\n    head now: b2\n", "\n  audit chain _system: 1 row, ok\n    head now: c3\n",
				"\n  1 session ended", "\n  1 API token works again, also if it was revoked after the backup:\n    \"deploy\\x1b[2J\" of alice, until 2026-12-31\n",
				"\n  2. Revoke the tokens that must not work: in the page Access, or all of them with mitoshi restore --in-place --revoke-tokens.\n",
				"\n  3. Start a full synchronization at your identity provider: the directory has 1 active account here, also those that were disabled after the backup.\n",
			},
			never: []string{"\x1b", "\u202e"},
		},
		"two tokens": {
			back: store.Settled{Tokens: []model.APIToken{token("nightly", model.OwnerService, "ci"), token("laptop", model.OwnerUser, "zoe")}},
			says: []string{"\n  2 API tokens work again, also those that were revoked after the backup:\n    \"nightly\" of the service account ci, until 2026-12-31\n    \"laptop\" of zoe, until 2026-12-31\nWhat was changed"},
		},
		"a planned move": {
			back: store.Settled{Revoked: 3}, kept: true,
			says: []string{"\n  sessions kept: whoever was signed in at the time of the backup still is\n  3 API tokens revoked\n"}, never: []string{"everybody signs in once more", "works again"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			sum.Settled = tc.back
			printRestoreSummary(&out, sum, tc.kept)
			for _, words := range tc.says {
				if !strings.Contains(out.String(), words) {
					t.Errorf("it does not say %q:\n%s", words, out.String())
				}
			}
			for _, words := range tc.never {
				if strings.Contains(out.String(), words) {
					t.Errorf("it says %q:\n%s", words, out.String())
				}
			}
		})
	}
}
