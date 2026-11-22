package main

import (
	"log/slog"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/config"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorrelay"
)

// newErrorRelays builds the website's and the app's relays from the
// settings, or neither while error reports are off.
func newErrorRelays(settings config.Config, budget errorrelay.Counter, errors errorenvelope.Writer, logger *slog.Logger) (errorrelay.Routes, error) {
	routes := errorrelay.Routes{Errors: errors}
	if !settings.ErrorReportsEnabled {
		return routes, nil
	}
	// The website's reports come from its own pages, so from its origin.
	origin, err := errorrelay.OriginOf(settings.FrontendURL)
	if err != nil {
		return routes, err
	}
	if routes.Web, err = errorrelay.New(errorrelay.Options{
		Kind: errorrelay.Web, DSN: settings.ErrorReportsWebDSN, WebOrigin: origin,
		Environment: settings.ErrorReportsEnvironment, Budget: budget, Logger: logger,
	}); err != nil {
		return routes, err
	}
	routes.App, err = errorrelay.New(errorrelay.Options{
		Kind: errorrelay.App, DSN: settings.ErrorReportsAppDSN,
		Environment: settings.ErrorReportsEnvironment, Budget: budget, Logger: logger,
	})
	return routes, err
}
