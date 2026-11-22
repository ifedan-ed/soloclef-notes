package jmapaccounts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapmail"
)

// The opt-in tests below ask a real Postgres what only it can answer: that
// every statement names the owner, that a connect of the same mailbox
// replaces its row in place, and that a test's result is kept. They are
// skipped unless the variable names a throwaway database at the schema
// soloclef_schema's `migrate up` makes; they empty it.
//
//	SOLOCLEF_API_TEST_JMAPACCOUNTS_DATABASE=postgres://check:check@127.0.0.1:39827/check \
//	  go test ./jmapaccounts/ -run OverARealDatabase -count=1 -v
const databaseVariable = "SOLOCLEF_API_TEST_JMAPACCOUNTS_DATABASE"

const ben = "bbbbbbbb-0000-4000-8000-000000000002"

func realDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := os.Getenv(databaseVariable)
	if address == "" {
		t.Skipf("%s is not set; this test needs a throwaway Postgres", databaseVariable)
	}
	pool, err := pgxpool.New(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), `TRUNCATE "user" CASCADE;
		INSERT INTO "user" (id, email) VALUES ('`+ada+`', 'ada@example.test'), ('`+ben+`', 'ben@example.test');`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestTheMailboxRowsOverARealDatabase(t *testing.T) {
	pool := realDatabase(t)
	ctx := context.Background()
	seal, err := NewSeal("deployment-secret")
	if err != nil {
		t.Fatal(err)
	}
	signIn := SignIn{Rows: Store{Pool: pool}, Seal: seal, Now: time.Now, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := signIn.Check(); err != nil {
		t.Fatal(err)
	}
	store := Store{Pool: pool}

	sealed, err := seal.Close(ada, Secrets{Password: "ada-password"})
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.Save(ctx, ada, NewMailbox{ServerURL: "https://mail.example.test", Username: "ada@example.test",
		Sealed: sealed, CanSend: true})
	if err != nil || account.Label != "ada@example.test" || account.LastTested.IsZero() || account.LastTestError != "" {
		t.Fatalf("save = %+v, %v", account, err)
	}

	t.Run("the password is sealed to its owner", func(t *testing.T) {
		_, credential, err := signIn.Credential(ctx, ada, account.ID)
		if err != nil || credential.Password != "ada-password" || credential.Username != "ada@example.test" {
			t.Fatalf("credential = %+v, %v", credential, err)
		}
		var column string
		if err := pool.QueryRow(ctx, `SELECT credentials FROM jmap_mail_accounts WHERE id = $1`, account.ID).Scan(&column); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(column, "ada-password") || !strings.HasPrefix(column, "v1:") {
			t.Fatalf("the column holds the password in the clear: %q", column)
		}
		// The same ciphertext on Ben's row does not open.
		benSealed, _ := seal.Close(ben, Secrets{Password: "p"})
		benAccount, err := store.Save(ctx, ben, NewMailbox{ServerURL: "https://mail.example.test", Username: "ben@example.test", Sealed: benSealed})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE jmap_mail_accounts SET credentials = $1 WHERE id = $2`, column, benAccount.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := signIn.Credential(ctx, ben, benAccount.ID); !jmapmail.IsSignInRefused(err) {
			t.Fatalf("Ada's sealed password opened on Ben's row: %v", err)
		}
	})

	t.Run("another account sees and changes none of it", func(t *testing.T) {
		if _, _, err := signIn.Credential(ctx, ben, account.ID); !errors.Is(err, ErrNoAccount) {
			t.Errorf("Ben signed in to Ada's mailbox: %v", err)
		}
		if _, err := store.RecordTest(ctx, ben, account.ID, "x", nil); !errors.Is(err, ErrNoAccount) {
			t.Errorf("Ben recorded a test on Ada's mailbox: %v", err)
		}
		if err := store.Remove(ctx, ben, account.ID); !errors.Is(err, ErrNoAccount) {
			t.Errorf("Ben removed Ada's mailbox: %v", err)
		}
		listed, err := store.Accounts(ctx, ben)
		if err != nil || len(listed) != 1 || listed[0].Username != "ben@example.test" {
			t.Errorf("Ben's list = %+v, %v", listed, err)
		}
	})

	t.Run("a test's result is kept, and a failure keeps can_send", func(t *testing.T) {
		if _, err := store.RecordTest(ctx, ada, account.ID, "The server refused the app password", nil); err != nil {
			t.Fatal(err)
		}
		listed, _ := store.Accounts(ctx, ada)
		if listed[0].LastTestError != "The server refused the app password" || !listed[0].CanSend || listed[0].LastTested.IsZero() {
			t.Fatalf("after a failed test: %+v", listed[0])
		}
		no := false
		if _, err := store.RecordTest(ctx, ada, account.ID, "", &no); err != nil {
			t.Fatal(err)
		}
		listed, _ = store.Accounts(ctx, ada)
		if listed[0].LastTestError != "" || listed[0].CanSend {
			t.Fatalf("after a passed test that may not send: %+v", listed[0])
		}
	})

	t.Run("a refused mailbox is reconnected in place with a new password", func(t *testing.T) {
		if err := store.MarkReconnect(ctx, ada, account.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := signIn.Credential(ctx, ada, account.ID); !jmapmail.IsSignInRefused(err) {
			t.Fatalf("a mailbox to reconnect opened: %v", err)
		}
		fresh, _ := seal.Close(ada, Secrets{Password: "new-password"})
		again, err := store.Save(ctx, ada, NewMailbox{Label: "Work", ServerURL: "https://mail.example.test", Username: "ada@example.test",
			Sealed: fresh, CanSend: true})
		if err != nil || again.ID != account.ID || again.NeedsReconnect || again.Label != "Work" || !again.CreatedAt.Equal(account.CreatedAt) {
			t.Fatalf("reconnect = %+v, %v", again, err)
		}
		if _, credential, err := signIn.Credential(ctx, ada, account.ID); err != nil || credential.Password != "new-password" {
			t.Fatalf("after reconnecting: %+v, %v", credential, err)
		}
		if err := store.Remove(ctx, ada, account.ID); err != nil {
			t.Fatal(err)
		}
		if err := store.Remove(ctx, ada, account.ID); !errors.Is(err, ErrNoAccount) {
			t.Fatalf("a second remove: %v", err)
		}
	})
}
