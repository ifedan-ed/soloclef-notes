package main

// soloclef-api app-updates: the phone app's over-the-air updates
// (internal/appupdates). soloclef_mobile/scripts/publish-update.sh (on the
// app's branch) runs these in a one-off api container of the running stack,
// with the export folder, the app config, the private key and the
// certificate mounted read-only; docs/app-updates.md has the whole
// procedure.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/appupdates"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/config"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/database"
)

const appUpdatesCommand = "app-updates"

const appUpdatesUsage = `usage:
  soloclef-api app-updates publish -dir EXPORT -config APP_CONFIG.json -platform ios|android -channel CHANNEL
                                   -runtime RUNTIME -keyid KEYID -key PRIVATE_KEY.pem -certificate CERT.pem
                                   [-message TEXT] [-commit SHA] [-unseen-ok] [-dry]
  soloclef-api app-updates rollback -platform ios|android -channel CHANNEL -runtime RUNTIME -keyid KEYID
                                    -key PRIVATE_KEY.pem -certificate CERT.pem [-message TEXT]
  soloclef-api app-updates list
  soloclef-api app-updates prune -keep N
  soloclef-api app-updates delete -id UPDATE_ID

The asset addresses in a published manifest are built on the deployment's
SOLOCLEF_API_PUBLIC_URL, and the app config must ask that address.`

// appUpdates runs the command against the database and public address this
// deployment names.
func appUpdates(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(appUpdatesUsage)
	}
	settings, err := config.FromEnvironment()
	if err != nil {
		return err
	}
	if settings.PublicURL == "" {
		return errors.New("SOLOCLEF_API_PUBLIC_URL is empty: a manifest's file addresses are built on it")
	}
	// A publish compresses a few MB at Brotli's best level and stores it;
	// minutes are plenty, and a stuck database still ends the command.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := database.Open(ctx, settings.DatabaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	return runAppUpdates(ctx, out, appupdates.NewStore(pool), settings.PublicURL, args[0], args[1:], time.Now())
}

// runAppUpdates is the command once the store and the public address are in
// hand: the seam app_updates_test.go drives.
func runAppUpdates(ctx context.Context, out io.Writer, store *appupdates.Store, publicURL, action string, args []string, now time.Time) error {
	switch action {
	case "publish", "rollback", "list", "prune", "delete":
	default:
		return errors.New(appUpdatesUsage)
	}
	fs := flag.NewFlagSet("soloclef-api app-updates "+action, flag.ContinueOnError)
	fs.SetOutput(out)
	dir := fs.String("dir", "", "the `npx expo export` folder")
	cfgPath := fs.String("config", "", "`npx expo config --type public --json` of the same checkout")
	platform := fs.String("platform", "", "ios or android")
	channel := fs.String("channel", "", "the builds' channel (expo-channel-name)")
	runtime := fs.String("runtime", "", "the builds' runtime version (their fingerprint)")
	keyPath := fs.String("key", "", "the private key (PEM)")
	certPath := fs.String("certificate", "", "the app's code signing certificate (PEM)")
	keyID := fs.String("keyid", "", "the app config's updates.codeSigningMetadata.keyid")
	message := fs.String("message", "", "what changed")
	commit := fs.String("commit", "", "the git commit the export was made from")
	unseenOK := fs.Bool("unseen-ok", false, "publish to a runtime no installed build has asked about yet (builds not installed yet)")
	dry := fs.Bool("dry", false, "build, sign and check, store nothing")
	keep := fs.Int("keep", 0, "updates to keep per channel, platform and runtime (prune)")
	id := fs.String("id", "", "an update or directive id (delete)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected %q\n%s", fs.Arg(0), appUpdatesUsage)
	}

	// signer reads the key and certificate the flags name and checks them
	// against each other (appupdates.NewSigner).
	signer := func() (*appupdates.Signer, []byte, error) {
		if *keyPath == "" || *certPath == "" {
			return nil, nil, errors.New("-key and -certificate are required")
		}
		keyPEM, err := os.ReadFile(*keyPath)
		if err != nil {
			return nil, nil, err
		}
		certPEM, err := os.ReadFile(*certPath)
		if err != nil {
			return nil, nil, err
		}
		s, err := appupdates.NewSigner(keyPEM, certPEM, *keyID, now)
		return s, certPEM, err
	}

	switch action {
	case "publish":
		if *dir == "" || *cfgPath == "" {
			return errors.New("-dir and -config are required\n" + appUpdatesUsage)
		}
		raw, err := os.ReadFile(*cfgPath)
		if err != nil {
			return err
		}
		var appConfig map[string]any
		if err := json.Unmarshal(raw, &appConfig); err != nil {
			return fmt.Errorf("%s: %w", *cfgPath, err)
		}
		// Checked first: a config that asks another server is the commonest
		// mistake, and the cheapest to catch.
		if err := appupdates.CheckAppConfig(appConfig, publicURL); err != nil {
			return err
		}
		s, certPEM, err := signer()
		if err != nil {
			return err
		}
		ex, err := appupdates.ReadExport(*dir, *platform)
		if err != nil {
			return err
		}
		if err := installedRuntime(ctx, out, store, *channel, *platform, *runtime, *unseenOK); err != nil {
			return err
		}
		row, files, err := appupdates.Publish(appupdates.Publication{Export: ex, Channel: *channel, Runtime: *runtime,
			ExpoConfig: appConfig, PublicURL: publicURL, Message: *message, Commit: *commit, Now: now}, s)
		if err != nil {
			return err
		}
		// Check the signature the way a phone will, with the certificate
		// alone, before anything is stored.
		if err := appupdates.Verify(certPEM, row.Signature, row.Body, *keyID, now); err != nil {
			return fmt.Errorf("the new manifest's signature does not verify: %w", err)
		}
		var plain, gz, br int
		for _, f := range files {
			plain, gz, br = plain+len(f.Body), gz+len(f.Gzip), br+len(f.Brotli)
		}
		verb := "Published"
		if *dry {
			verb = "Would publish"
		}
		fmt.Fprintf(out, "%s update %s: %s, channel %s, runtime %s\n", verb, row.ID, row.Platform, row.Channel, row.Runtime)
		fmt.Fprintf(out, "  %d files (bundle and %d assets): %s as they are, %s gzip, %s brotli\n",
			len(files), len(files)-1, megabytes(plain), megabytes(gz), megabytes(br))
		fmt.Fprintf(out, "  signed with key id %q; the signature verifies with the certificate (valid %d more days)\n",
			*keyID, int(s.NotAfter.Sub(now).Hours()/24))
		if *dry {
			return nil
		}
		return store.Save(ctx, row, files)

	case "rollback":
		s, certPEM, err := signer()
		if err != nil {
			return err
		}
		row, err := appupdates.RollBack(*channel, *platform, *runtime, *message, now, s)
		if err != nil {
			return err
		}
		if err := appupdates.Verify(certPEM, row.Signature, row.Body, *keyID, now); err != nil {
			return fmt.Errorf("the directive's signature does not verify: %w", err)
		}
		if err := store.Save(ctx, row, nil); err != nil {
			return err
		}
		fmt.Fprintf(out, "Rolled back %s, channel %s, runtime %s (directive %s): phones there return to the built-in update at their next start.\n",
			row.Platform, row.Channel, row.Runtime, row.ID)
		return nil

	case "list":
		lines, err := store.Lines(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "CHANNEL\tPLATFORM\tRUNTIME\tCURRENT\tPUBLISHED\tCOMMIT\tUPDATES\tBUILDS LAST ASKED")
		for _, l := range lines {
			current, when, commit := "nothing published", "", ""
			if l.Latest != nil {
				current = l.Latest.Kind + " " + l.Latest.ID
				when = l.Latest.CreatedAt.UTC().Format("2006-01-02 15:04Z")
				commit = shortCommit(l.Latest.Commit)
			}
			asked := "never"
			if l.LastAsked != nil {
				asked = l.LastAsked.UTC().Format("2006-01-02 15:04Z")
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\n", l.Channel, l.Platform, l.Runtime, current, when, commit, l.Updates, asked)
		}
		return tw.Flush()

	case "prune":
		n, f, err := store.Prune(ctx, *keep)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed %d older updates and %d files no update uses.\n", n, f)
		return nil

	case "delete":
		if *id == "" {
			return errors.New("-id is required")
		}
		ok, err := store.Delete(ctx, *id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("no update or directive %s", *id)
		}
		fmt.Fprintf(out, "Deleted %s. Its files go at the next prune.\n", *id)
		return nil
	}
	return errors.New(appUpdatesUsage) // unreachable: the actions are checked above
}

// installedRuntime refuses a publish to a runtime no installed build has
// asked about, unless -unseen-ok says the builds are not installed yet. An
// update for a runtime nobody runs is stored, signed and never fetched,
// without a word; this is where that mistake is caught.
func installedRuntime(ctx context.Context, out io.Writer, store *appupdates.Store, channel, platform, runtime string, unseenOK bool) error {
	last, ok, err := store.LastAsked(ctx, channel, platform, runtime)
	switch {
	case err != nil:
		return err
	case ok:
		fmt.Fprintf(out, "Installed builds on this runtime last asked %s.\n", last.UTC().Format("2006-01-02 15:04Z"))
		return nil
	case unseenOK:
		fmt.Fprintln(out, "No installed build has asked about this runtime yet (-unseen-ok): it reaches builds with it once they are installed.")
		return nil
	}
	return fmt.Errorf("no %s build on channel %s has asked for runtime %s: no installed build would get this update.\n"+
		"Check the runtime against the build (soloclef-api app-updates list shows what builds ask for), or pass -unseen-ok for builds not installed yet",
		platform, channel, runtime)
}

func megabytes(n int) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

// shortCommit cuts a commit to 12 characters for the table. The runtime is
// printed whole: it is what a rollback is given.
func shortCommit(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
