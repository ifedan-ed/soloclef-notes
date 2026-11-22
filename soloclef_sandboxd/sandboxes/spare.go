package sandboxes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// # The warm spare
//
// The service keeps one started, idle sandbox that belongs to nobody: the
// spare. It is made by spec() like any sandbox, with the spare's limits
// (Manager.spareLimits, the same values the API and the worker ask for), so
// it is confined exactly as a container made for a thread would be; only its
// labels differ.
//
// A request for a new thread's sandbox whose limits are the spare's takes
// it (takeSpare, under the registry's lock, so two requests can never take
// one spare), and KeepSpare at once starts another. A request with other
// limits, or one that finds no spare ready, is given a container made for
// it, as every request was before spares; that is the ordinary path, logged
// at info.
//
// Each thread's files stay its own: a spare is only ever handed out once,
// and never runs anything before. It is in neither of the registry's maps
// until it is given to a thread, so no command or file transfer can reach
// it by its id, and the sweep never sees it; a spare an earlier start of the
// service made is never handed out at all (Adopt retires it).
//
// The spare also keeps the sandbox image in use at every moment: between
// jobs it is the image's one container, so a clean-up of unused images never
// takes the image (about 12 GB to rebuild).

// spare is the spare that is ready.
type spare struct {
	id string
	// imageID is the image the reference named when the spare was made.
	// A spare made before the image was rebuilt is not given out (claim),
	// so a new image is used from the next sandbox on, as a made one would.
	imageID string
	// handedOut is set when the spare is taken; it is never taken twice.
	handedOut bool
}

// spareRetryFirst and spareRetryMost bound the wait between failed attempts
// to make a spare: a daemon that is busy or briefly down is not hammered,
// and one that recovers has a spare again within a minute.
const (
	spareRetryFirst = time.Second
	spareRetryMost  = time.Minute
)

// errStaleSpare is a spare of an earlier build of the image.
var errStaleSpare = errors.New("the spare is of an earlier build of the sandbox image")

// wantSpare asks KeepSpare for a spare. It never blocks: one ask pending is
// as good as several.
func (m *Manager) wantSpare() {
	select {
	case m.spareWanted <- struct{}{}:
	default:
	}
}

// KeepSpare makes a spare whenever one is wanted (at start, after a spare is
// taken or found dead) until ctx ends. A failure is logged and tried again
// after a wait that doubles up to retryMost; it never stops the service,
// and requests meanwhile are given containers made for them.
func (m *Manager) KeepSpare(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.spareWanted:
		}
		wait := m.retryFirst
		for {
			err := m.fillSpare(ctx)
			if m.spareTried != nil {
				m.spareTried(err)
			}
			if err == nil || ctx.Err() != nil {
				break
			}
			m.log.Error("sandbox: making the spare failed; it is tried again", "error", err, "retry_in", wait.String())
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(2*wait, m.retryMost)
		}
	}
}

// fillSpare makes and starts a spare if none is ready, then removes the
// spares an earlier start left (Adopt). Only KeepSpare calls it, so there is
// never more than one spare being made.
func (m *Manager) fillSpare(ctx context.Context) error {
	m.mu.Lock()
	ready := m.spare != nil
	m.mu.Unlock()
	if ready {
		return nil
	}
	imageID, err := m.engine.ImageID(ctx, m.image.Reference)
	if err != nil {
		return fmt.Errorf("finding the sandbox image: %w", err)
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	// A name of its own each time: the spare it follows may still hold the
	// old one while it is being renamed for its thread.
	id, err := m.engine.Create(ctx, m.containerName(spareKind, hex.EncodeToString(suffix)), m.spec(m.spareLimits, m.spareLabels()))
	if err != nil {
		return fmt.Errorf("creating the spare: %w", err)
	}
	if err := m.engine.Start(ctx, id); err != nil {
		m.removeQuietly(id)
		return fmt.Errorf("starting the spare: %w", err)
	}
	m.mu.Lock()
	m.spare = &spare{id: id, imageID: imageID}
	retiring := m.retiring
	m.retiring = nil
	m.mu.Unlock()
	for _, old := range retiring {
		m.removeQuietly(old)
	}
	m.log.Info("sandbox: a spare is ready", "container", id, "retired", len(retiring))
	return nil
}

// takeSpare takes the spare for a request, if one is ready and its limits
// are the request's, and asks for the next. m.mu is held.
func (m *Manager) takeSpare(request Request) *spare {
	taken := m.spare
	switch {
	case taken == nil:
		m.log.Info("sandbox: no spare is ready; a new sandbox is made", "key", request.Key)
		return nil
	case request.limits() != m.spareLimits:
		m.log.Info("sandbox: the request's limits are not the spare's; a new sandbox is made",
			"key", request.Key, "nano_cpus", request.NanoCPUs, "memory_bytes", request.MemoryBytes,
			"spare_nano_cpus", m.spareLimits.NanoCPUs, "spare_memory_bytes", m.spareLimits.MemoryBytes)
		return nil
	}
	m.spare = nil
	m.wantSpare()
	if taken.handedOut {
		// Cannot happen: a spare leaves m.spare as it is taken. Should it
		// ever, it is not given out a second time.
		m.log.Error("sandbox: a spare was about to be given out twice; it is not", "container", taken.id)
		return nil
	}
	taken.handedOut = true
	return taken
}

// claim makes a taken spare the request's thread's sandbox: its claim is
// written (claims.go), then it is given its thread's name, which also proves
// the container still exists. A spare of an earlier image build is
// errStaleSpare. On any error the caller removes the spare.
func (m *Manager) claim(ctx context.Context, taken *spare, request Request) (string, error) {
	current, err := m.engine.ImageID(ctx, m.image.Reference)
	if err != nil {
		return "", fmt.Errorf("finding the sandbox image: %w", err)
	}
	if current != taken.imageID {
		return "", errStaleSpare
	}
	record := claim{Kind: request.Kind, Key: request.Key, Account: request.Account,
		IdleTTLSeconds: int64(request.IdleTTL / time.Second)}
	if err := m.claims.save(taken.id, record); err != nil {
		return "", err
	}
	if err := m.engine.Rename(ctx, taken.id, m.containerName(request.Kind, request.Key)); err != nil {
		if removeErr := m.claims.remove(taken.id); removeErr != nil {
			m.log.Warn("sandbox: removing a claim failed; the next start removes it", "container", taken.id, "error", removeErr)
		}
		return "", fmt.Errorf("naming the spare for thread %s: %w", request.Key, err)
	}
	m.log.Info("sandbox: the spare was given to a thread", "container", taken.id, "key", request.Key, "account", request.Account)
	return taken.id, nil
}

// checkSpare replaces a spare whose container has stopped or gone. It is
// part of the sweep, since a spare runs nothing that would notice. Nothing
// else replaces a dead spare before it is taken; one taken dead fails its
// rename, and the request is given a container made for it.
func (m *Manager) checkSpare(ctx context.Context) {
	m.mu.Lock()
	current := m.spare
	m.mu.Unlock()
	if current == nil {
		return
	}
	found, err := m.engine.List(ctx, labelStack+"="+m.stack, labelKind+"="+string(spareKind))
	if err != nil {
		m.log.Warn("sandbox: checking the spare failed", "error", err)
		return
	}
	for _, container := range found {
		if container.ID == current.id && container.State == "running" {
			return
		}
	}
	m.mu.Lock()
	if m.spare != current {
		// Taken meanwhile: its claim, not this check, decides.
		m.mu.Unlock()
		return
	}
	m.spare = nil
	m.wantSpare()
	m.mu.Unlock()
	m.log.Warn("sandbox: the spare stopped; it is replaced", "container", current.id)
	m.removeQuietly(current.id)
}

// SpareReady says whether a spare is ready, for the tests and the log.
func (m *Manager) SpareReady() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.spare != nil
}
