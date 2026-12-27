package codemanager

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
)

// errNotCurrent reports a retry of a deploy that is not its environment's
// latest successful one: its code is no longer what is on disk.
type errNotCurrent struct {
	environment string
	current     int64
}

func (e *errNotCurrent) Error() string {
	return fmt.Sprintf("this is not the latest successful deploy of %s; that is deploy %d", e.environment, e.current)
}

// activateDeploy asks the Puppet servers again to load the code of an
// environment's latest successful deploy. Nothing is fetched or deployed.
// It answers 200 with the deploy whether or not it is live afterwards:
// asking worked, and the deploy says how each server answered.
func (h *Handlers) activateDeploy(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("action") != "activate" {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid deploy id"))
		return
	}
	deploy, err := h.store.GetDeploy(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if deploy.Status != StatusSucceeded || deploy.Environment == nil {
		writeError(w, http.StatusConflict, errors.New("only a successful deploy can be made live"))
		return
	}
	if h.cacheFlush == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("no Puppet server is configured: set %s", puppetServerSetting))
		return
	}

	// Under the environment's deploy lease, so that a deploy cannot swap
	// the code, or record its own result, half way through.
	var updated Deploy
	retry := func(ctx context.Context) error {
		updated, err = h.activateLocked(ctx, deploy, r)
		return err
	}
	acquired := true
	if h.deployLeases == nil {
		err = retry(r.Context())
	} else {
		acquired, err = h.deployLeases.Hold(r.Context(), DeployLeaseName(*deploy.Environment), retry)
	}
	var notCurrent *errNotCurrent
	switch {
	case errors.As(err, &notCurrent):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
	case !acquired:
		writeError(w, http.StatusConflict, ErrDeployInProgress)
	default:
		writeJSON(w, http.StatusOK, updated)
	}
}

func (h *Handlers) activateLocked(ctx context.Context, deploy Deploy, r *http.Request) (Deploy, error) {
	environment := *deploy.Environment
	// Checked inside the lease: a deploy may have finished since.
	current, err := h.store.CurrentDeployID(ctx, environment)
	if err != nil {
		return Deploy{}, err
	}
	if current != deploy.ID {
		return Deploy{}, &errNotCurrent{environment: environment, current: current}
	}

	// Once a server has been told, the result is recorded even if whoever
	// asked has gone away.
	ctx = context.WithoutCancel(ctx)
	detail := h.flushEnvironmentCache(ctx, environment)
	if err := h.store.SetActivation(ctx, deploy.ID, detail); err != nil {
		return Deploy{}, err
	}

	event := auditlog.Event{Action: "deploy.activated", ResourceType: "deploy", ResourceID: strconv.FormatInt(deploy.ID, 10)}
	if detail.Activation() == ActivationLive {
		// Anything read from the old code has to be read afresh, as
		// after a deploy.
		if err := PublishDeployed(h.bus, deploy.Source, environment, deploy.Ref); err != nil {
			h.logger.Error("failed to publish deployment-ready event", "error", err, "environment", environment)
		}
		h.recordActivity(r, event.Action, fmt.Sprintf("made deployed code of %s live (%s)", environment, deploy.Ref))
	} else {
		event.Action = "deploy.activation_failed"
		problems := strings.Join(detail.problems(), "; ")
		h.logger.Warn("deployed code is still not live", "environment", environment, "problem", problems)
		h.recordActivity(r, event.Action, fmt.Sprintf("tried to make deployed code of %s live, but %s", environment, problems))
	}
	h.recordAudit(r, event)
	h.access.note(detail)

	return h.store.GetDeploy(ctx, deploy.ID)
}
