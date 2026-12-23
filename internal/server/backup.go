package server

import (
	"cmp"
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/backup"
	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const restoreAdminEnv = "MITOSHI_RESTORE_ADMIN_STORE"

type backupTarget struct {
	dsn, direct, blobs string
	vector             bool
}

func targetOf(c *cli.Command, stderr io.Writer, needs ...string) (t backupTarget, code int, ok bool) {
	path := c.Lookup("config").Value.String()
	t.dsn = cmp.Or(c.Lookup("store").Value.String(), os.Getenv(migrateDSNEnv))
	if t.dsn == "" {
		needs = append(needs, "config|store")
	}
	if wrong := c.Missing(needs...); wrong != "" {
		return t, c.Misuse(stderr, wrong), false
	}
	wrong := "--store takes a postgres:// address, and so does $" + migrateDSNEnv + "."
	if path != "" {
		cfg, err := srvconfig.LoadConfig(path)
		if err != nil {
			say(stderr, "mitoshi:", err)
			return t, 2, false
		}
		t.dsn, t.direct = cfg.Store, cfg.Platform.Postgres.DirectDSN
		t.vector = cfg.AI.Enabled && cfg.AI.Retrieval.Embeddings.Enabled
		if cfg.Platform.Blobs.Kind == "file" {
			t.blobs = cfg.Platform.Blobs.File.Dir
		}
		wrong = "the server of this configuration keeps nothing in Postgres: its store is no postgres:// address."
	}
	if !strings.HasPrefix(t.dsn, "postgres") {
		return t, c.Misuse(stderr, wrong), false
	}
	return t, 0, true
}

// MainBackup writes a backup directory: a pg_dump custom-format dump, a copy of the file blob directory and a manifest with the schema versions.
func MainBackup(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("backup", "", "Writes a backup of a team server into a new folder: a dump of Postgres, the files of its blob folder and a manifest.").
		Example("mitoshi backup --config mitoshi.yaml --out backup-monday", "write it into the new folder backup-monday").First("out", "config", "store")
	fs.String("config", "", "configuration `file` of the server")
	fs.String("store", "", "postgres:// `DSN` of a role with BYPASSRLS (default $"+migrateDSNEnv+")")
	out := fs.String("out", "", "new `folder` for the backup")
	blobs := fs.String("blobs", "", "blob `folder` to copy (default platform.blobs.file.dir of the configuration)")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	t, code, ok := targetOf(fs, stderr, "out")
	if !ok {
		return code
	}
	if *blobs != "" {
		t.blobs = *blobs
	}
	m, err := backup.Backup(ctx, backup.BackupOptions{DSN: t.dsn, Out: *out, BlobsDir: t.blobs, Version: governance.Version(), Stdout: stdout, Stderr: stderr})
	if err != nil {
		say(stderr, "mitoshi: backup:", err)
		return 1
	}
	say(stdout, "mitoshi: backup written to", *out)
	say(stdout, "  dump:", m.Dump, m.DumpBytes, "bytes, sha256", m.DumpSHA256)
	say(stdout, "  schema:", len(m.Schema), "migrations, latest", m.Schema[len(m.Schema)-1])
	if m.Blobs != nil {
		say(stdout, "  blobs:", m.Blobs.Files, "files,", m.Blobs.Bytes, "bytes")
	} else {
		say(stdout, "  blobs: not copied (no file blob directory; protect an S3 bucket with versioning and replication)")
	}
	say(stdout, "  not included: the session key, the GitHub App key and the webhook secret; keep them in your secret store")
	return 0
}

// MainRestore brings a backup back into an empty database, or takes a database that its provider brought back, and makes it ready for a server: migrations, the end of the sessions, a row in every audit chain and the check of those chains.
func MainRestore(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("restore", "", "Brings a backup back into an empty database and makes it ready for a server: applies the pending migrations, ends the sessions, notes the restore in the audit log and checks its chains.").
		Example("mitoshi restore --config mitoshi.yaml --from backup-monday", "read it back into an empty database").
		Example("mitoshi restore --config mitoshi.yaml --in-place", "make a database ready that your provider brought back").First("from", "in-place", "config", "store")
	fs.String("config", "", "configuration `file` of the server; its store is the DSN of the schema owner")
	fs.String("store", "", "postgres:// `DSN` of the schema owner (default $"+migrateDSNEnv+")")
	admin := fs.String("admin-store", "", "postgres:// `DSN` of a role with BYPASSRLS and CREATEROLE that runs pg_restore (default $"+restoreAdminEnv+", else the DSN of the owner)")
	from := fs.String("from", "", "`folder` that mitoshi backup wrote, or one dump of pg_dump in its custom format")
	inPlace := fs.Bool("in-place", false, "the database holds the old state already, from your provider's own backup; only make it ready")
	blobs := fs.String("blobs", "", "`folder` for the blobs (default platform.blobs.file.dir of the configuration)")
	clean := fs.Bool("clean", false, "delete what is in the database first, instead of refusing one that is not empty")
	keepSessions := fs.Bool("keep-sessions", false, "do not sign everybody out; only for a move that was planned, with the server stopped before the backup")
	revokeTokens := fs.Bool("revoke-tokens", false, "revoke every API token too, because the ones that were revoked after the backup work again")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	if *inPlace && (*from != "" || *clean || *blobs != "" || *admin != "") {
		return fs.Misuse(stderr, "--in-place takes the database as it is; leave out --from, --clean, --blobs and --admin-store.")
	}
	t, code, ok := targetOf(fs, stderr, "from|in-place")
	if !ok {
		return code
	}
	if *blobs != "" {
		t.blobs = *blobs
	}
	if *admin == "" {
		*admin = os.Getenv(restoreAdminEnv)
	}
	if *admin == "" {
		*admin = t.dsn
	}
	known, err := store.SchemaVersions()
	if err != nil {
		say(stderr, "mitoshi: restore:", err)
		return 1
	}
	sum, err := backup.Restore(ctx, backup.RestoreOptions{
		Announce: func(src backup.Source) error {
			_, err := io.WriteString(stdout, restorePlan(src, t.blobs, *clean, *keepSessions, *revokeTokens))
			return err
		},
		From: *from, InPlace: *inPlace, AdminDSN: *admin, OwnerDSN: t.dsn, DirectDSN: t.direct, Vector: t.vector,
		BlobsDir: t.blobs, Clean: *clean, KeepSessions: *keepSessions, RevokeTokens: *revokeTokens, Actor: commandActor,
		Stderr: stderr, KnownSchema: known,
	})
	if err != nil {
		say(stderr, "mitoshi: restore:", err)
		return 1
	}
	printRestoreSummary(stdout, sum, *keepSessions)
	return 0
}

func restorePlan(src backup.Source, blobs string, clean, keepSessions, revokeTokens bool) string {
	m := src.Manifest
	var out strings.Builder
	switch {
	case m.Dump == "":
		say(&out, "mitoshi: this makes the database", src.Database, "ready for a server, after it was brought back from a backup. It will:")
	case src.Bare:
		say(&out, "mitoshi: this brings the database", src.Database, "back to the state in", m.Dump+". It will:")
	default:
		say(&out, "mitoshi: this brings the database", src.Database, "back to its state of", m.CreatedAt.Format("2006-01-02T15:04:05Z")+". It will:")
	}
	if clean {
		say(&out, "  - delete what is in that database now")
	}
	if m.Dump != "" {
		say(&out, "  - bring back the access of that time, also what was taken away since: people of the directory, bindings, linked GitHub accounts")
	}
	if keepSessions {
		say(&out, "  - keep the sessions: whoever was signed in at that time is signed in again, also somebody who lost the access since")
	} else {
		say(&out, "  - end every session: everybody signs in once more")
	}
	if revokeTokens {
		say(&out, "  - revoke every API token")
	} else {
		say(&out, "  - keep the API tokens: one that was revoked since works again (--revoke-tokens revokes them all)")
	}
	if m.Blobs != nil && blobs != "" {
		say(&out, "  - copy the stored logs to", blobs)
	}
	say(&out, "  - write", store.ActionRestore, "into every chain of the audit log")
	return out.String()
}

func printRestoreSummary(w io.Writer, sum backup.Summary, keptSessions bool) {
	m, back := sum.Manifest, sum.Settled
	say(w, "mitoshi: restore verified")
	switch {
	case m.Dump == "":
		say(w, "  backup: none was read, because the database held the old state already")
	case sum.Bare:
		say(w, "  backup:", m.Dump+", without a manifest beside it, so its checksum was not compared")
	default:
		say(w, "  backup taken:", m.CreatedAt.Format("2006-01-02T15:04:05Z"), "by", m.Binary)
	}
	if !back.Until.IsZero() {
		say(w, "  its last sign of life:", back.Until.Format(time.RFC3339))
	}
	say(w, "  schema in it:", len(m.Schema), "migrations, latest", m.Schema[len(m.Schema)-1])
	if len(sum.Applied) == 0 {
		say(w, "  migrations applied after restore: none")
	} else {
		say(w, "  migrations applied after restore:", strings.Join(sum.Applied, ", "))
	}
	say(w, "  rows: runs", sum.Rows["runs"], "audit", sum.Rows["audit"], "settings_versions", sum.Rows["settings_versions"], "test_quarantine", sum.Rows["test_quarantine"], "e2e_runs", sum.Rows["e2e_runs"])
	for _, c := range sum.Chains {
		say(w, "  audit chain", c.Tenant+":", plural(c.Entries, "row")+", ok")
		if h := back.Heads[c.Tenant]; h.Hash != "" {
			say(w, "    head in the backup:", h.Hash)
		}
		say(w, "    head now:", c.Head)
	}
	if sum.BlobsFiles > 0 {
		say(w, "  blobs restored:", sum.BlobsFiles, "files")
	}
	printAccessThatCameBack(w, back, keptSessions)
}

func printAccessThatCameBack(w io.Writer, back store.Settled, keptSessions bool) {
	if keptSessions {
		say(w, "  sessions kept: whoever was signed in at the time of the backup still is")
	} else {
		say(w, " ", plural(back.Sessions, "session"), "ended: everybody signs in once more")
	}
	if back.Revoked > 0 {
		say(w, " ", plural(back.Revoked, "API token"), "revoked")
	}
	steps := []string{"Compare each head in the backup with the one that you recorded outside the database."}
	if n := len(back.Tokens); n > 0 {
		work := "tokens work again, also those that were revoked after the backup:"
		if n == 1 {
			work = "token works again, also if it was revoked after the backup:"
		}
		say(w, " ", n, "API", work)
		for _, t := range back.Tokens {
			owner := shown(t.Owner)
			if t.OwnerKind != model.OwnerUser {
				owner = "the service account " + owner
			}
			say(w, "   ", strconv.Quote(t.Name), "of", owner+", until", t.ExpiresAt.UTC().Format(time.DateOnly))
		}
		steps = append(steps, "Revoke the tokens that must not work: in the page Access, or all of them with mitoshi restore --in-place --revoke-tokens.")
	}
	if back.People > 0 {
		steps = append(steps, "Start a full synchronization at your identity provider: the directory has "+plural(back.People, "active account")+" here, also those that were disabled after the backup.")
	}
	steps = append(steps, "Read the page Access: its bindings, links to GitHub accounts and service accounts are those of the backup.", "Erase again who was erased after the backup.")
	say(w, "What was changed after the backup is gone, and what was taken away since is back. Before you let people in:")
	for i, step := range steps {
		say(w, " ", strconv.Itoa(i+1)+".", step)
	}
}
