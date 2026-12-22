package health

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/lock"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/logger"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/notify"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/operator"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
)

type Metadata = workflow.Metadata
type Env = workflow.Env
type Request = workflow.Request
type Plan = workflow.Plan
type RunState = workflow.RunState
type ConfigPlanRequest = workflow.ConfigPlanRequest

type HealthRunner struct {
	meta      Metadata
	rt        Env
	log       *logger.Logger
	runner    execpkg.Runner
	presenter *Presenter
}

const (
	verifyFailureNoRevisionsFound = VerifyFailureNoRevisionsFound
	verifyFailureIntegrityFailed  = VerifyFailureIntegrityFailed
	verifyFailureResultMissing    = VerifyFailureResultMissing
	verifyFailureAccessFailed     = VerifyFailureAccessFailed
	verifyFailureListingFailed    = VerifyFailureListingFailed
)

func NewHealthRunner(meta Metadata, rt Env, log *logger.Logger, runner execpkg.Runner) *HealthRunner {
	return &HealthRunner{
		meta:      meta,
		rt:        rt,
		log:       log,
		runner:    runner,
		presenter: NewPresenter(log, rt.Now),
	}
}

func NewFailureHealthReport(req *HealthRequest, checkType, message string, checkedAt time.Time) *Report {
	mode := ""
	label := ""
	target := ""
	if req != nil {
		label = req.Label
		target = req.Target()
		mode = req.Target()
		if checkType == "" {
			checkType = req.Command
		}
	}
	report := NewFailureReport(checkType, label, target, mode, message, checkedAt)
	report.setVerificationDepth(req != nil && req.Chunks)
	return report
}

func WriteHealthReport(w io.Writer, report *Report) error {
	return WriteReport(w, report)
}

func (h *HealthRunner) Run(req *Request) (*Report, int) {
	healthReq := NewHealthRequest(req)
	return h.run(&healthReq)
}

func (h *HealthRunner) run(req *HealthRequest) (*Report, int) {
	checkedAt := h.rt.Now()
	report := &Report{
		Status:    "healthy",
		CheckType: req.Command,
		Label:     req.Label,
		Target:    req.Target(),
		Mode:      req.Target(),
		CheckedAt: formatReportTime(checkedAt),
		StartedAt: checkedAt,
	}

	report.setVerificationDepth(req.Chunks)
	restoreDebugCommands := h.suppressCommandDebug()
	defer restoreDebugCommands()

	h.addRootProfileConfigWarning(report, req)

	cfg, plan, sec, err := h.prepare(req)
	if err != nil {
		h.presenter.PrintHeader(report)
		report.AddCheck("Environment", "fail", operator.Message(err))
		report.Finalize()
		h.maybeSendEarlyNotification(req, report)
		h.presenter.PrintReport(report)
		return report, ExitCode(report.Status)
	}
	report.Location = plan.Config.Location
	h.presenter.PrintHeader(report)

	state, stateErr := workflow.LoadRunState(h.meta, req.Label, req.Target())
	if stateErr != nil {
		if os.IsNotExist(stateErr) {
			report.AddCheck("Backup state", "warn", fmt.Sprintf("No prior backup state found at %s", workflow.StateFilePath(h.meta, req.Label, req.Target())))
		} else {
			report.AddCheck("Backup state", "warn", fmt.Sprintf("Could not read backup state: %v", stateErr))
		}
	} else {
		report.AddCheck("Backup state", "pass", "Available")
		report.LastSuccessAt = chooseLocalSuccessTime(state)
		report.LastSuccessfulVerifyAt = state.LastSuccessfulVerifyAt
		report.LastSuccessfulChunkVerifyAt = state.LastSuccessfulChunkVerifyAt
	}

	lockStatus, lockErr := lock.InspectTarget(h.meta.LockParent, req.Label, req.Target())
	if lockErr != nil {
		report.AddCheck("Lock", "warn", operator.Message(lockErr))
	} else {
		switch {
		case lockStatus.Active:
			report.AddCheck("Lock", "warn", fmt.Sprintf("Active lock detected (PID %d)", lockStatus.PID))
		case lockStatus.Stale:
			report.AddCheck("Lock", "warn", "Stale lock detected")
		default:
			report.AddCheck("Lock", "pass", "No active lock")
		}
	}

	dup, dupErr := h.prepareDuplicacySetup(plan, sec)
	if dupErr != nil {
		report.AddCheck("Duplicacy setup", "fail", operator.Message(dupErr))
		report.Finalize()
		h.maybeSendEarlyNotification(req, report)
		h.presenter.PrintReport(report)
		return report, ExitCode(report.Status)
	}
	defer dup.Cleanup()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dup.Context = ctx

	var visibleRevisions []duplicacy.RevisionInfo
	if localRepositoryRequiresSudo(cfg, h.rt) {
		h.runLocalRepositorySudoStatusChecks(report, req, plan)
	} else {
		visibleRevisions = h.runStatusChecks(report, req, cfg, plan, state, dup)
	}
	if req.Command == "doctor" || req.Command == "verify" {
		h.runDoctorChecks(report, req, cfg, plan)
	}
	if req.Command == "verify" {
		h.runVerifyChecks(report, cfg, dup, visibleRevisions)
	}

	stateKind := req.Command
	if report.VerificationPassed {
		stateKind = "verify_success"
		report.LastSuccessfulVerifyAt = formatReportTime(checkedAt)
		if req.Chunks {
			stateKind = "chunks_success"
			report.LastSuccessfulChunkVerifyAt = formatReportTime(checkedAt)
		}
	}
	if err := workflow.UpdateHealthCheckState(h.meta, req.Label, req.Target(), stateKind, checkedAt); err != nil {
		report.AddCheck("Health state", "warn", err.Error())
	}

	report.Finalize()
	if h.shouldSendNotification(req, cfg.Health, report.Status) {
		if payload := buildHealthNotificationPayload(h.rt, report); payload != nil {
			if err := notify.SendConfigured(cfg.Health.Notify, plan.Paths.SecretsFile, report.Target, payload); err != nil {
				report.AddCheck("Notification", "warn", operator.Message(err))
			} else {
				report.NotificationSent = true
				report.AddCheck("Notification", "pass", "Delivered")
			}
		}
	}
	report.Finalize()
	h.presenter.PrintReport(report)
	return report, ExitCode(report.Status)
}

func (h *HealthRunner) suppressCommandDebug() func() {
	type commandDebugController interface {
		SetDebugCommands(bool)
		DebugCommands() bool
	}

	controller, ok := h.runner.(commandDebugController)
	if !ok {
		return func() {}
	}

	previous := controller.DebugCommands()
	controller.SetDebugCommands(false)
	return func() {
		controller.SetDebugCommands(previous)
	}
}

func healthCheckSection(name string) string { return SectionForCheck(name) }
func healthCheckLabel(name string) string   { return LabelForCheck(name) }
func humanAge(d time.Duration) string       { return HumanAge(d) }
func humanAgo(d time.Duration) string       { return HumanAgo(d) }

func (h *HealthRunner) addVerifyFailureCode(report *Report, code string) {
	report.AddVerifyFailureCode(code)
}

func (h *HealthRunner) hasVerifyFailureCode(report *Report, code string) bool {
	return report.HasVerifyFailureCode(code)
}
