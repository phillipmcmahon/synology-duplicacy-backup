package restore

import (
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/presentation"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/secrets"
)

type restoreExecutionContext struct {
	plan       *Plan
	cfg        *configForRestore
	workspace  string
	mode       string
	secrets    *secrets.Secrets
	dup        *duplicacy.Setup
	cleanup    func()
	secretPath string
}

type configForRestore struct {
	Storage string
}

type restoreRunContext struct {
	prepared   bool
	paths      []string
	selections map[string]*drillSelection
	plan       *Plan
	storage    string
	secrets    *secrets.Secrets
	workspace  string
	meta       Metadata
}

func newRestoreRunContext(req *RestoreRequest, meta Metadata, rt Env, deps RestoreDeps) (*restoreRunContext, error) {
	planner := NewConfigPlanner(meta, rt)
	plan := planner.DeriveConfigPlan(req.PlanRequest())
	cfg, err := planner.LoadConfig(plan)
	if err != nil {
		return nil, err
	}
	plan.ApplyConfig(cfg, rt)
	applyRestoreConfigDefaults(req, cfg)
	if err := validateRestoreRepositoryPrivilege(req, cfg, rt); err != nil {
		return nil, err
	}

	storageSpec := duplicacy.NewStorageSpec(cfg.Storage)
	var sec *secrets.Secrets
	if storageSpec.NeedsSecrets() {
		sec, err = planner.LoadSecrets(plan)
		if err != nil {
			return nil, err
		}
		if err := storageSpec.ValidateSecrets(sec); err != nil {
			return nil, err
		}
	}

	workspace, err := resolvedRestoreRunWorkspace(req, rt, plan, cfg.Storage, sec, deps)
	if err != nil {
		return nil, err
	}
	if err := validateRestoreWorkspace(workspace, plan.Paths.SnapshotSource); err != nil {
		return nil, err
	}

	return &restoreRunContext{
		plan:      plan,
		storage:   cfg.Storage,
		secrets:   sec,
		workspace: workspace,
		meta:      meta,
	}, nil
}

func newRestoreExecutionContext(req *RestoreRequest, meta Metadata, rt Env, allowTemporary bool, deps RestoreDeps) (*restoreExecutionContext, error) {
	planner := NewConfigPlanner(meta, rt)
	plan := planner.DeriveConfigPlan(req.PlanRequest())
	cfg, err := planner.LoadConfig(plan)
	if err != nil {
		return nil, err
	}
	plan.ApplyConfig(cfg, rt)
	applyRestoreConfigDefaults(req, cfg)
	if err := validateRestoreRepositoryPrivilege(req, cfg, rt); err != nil {
		return nil, err
	}

	storageSpec := duplicacy.NewStorageSpec(cfg.Storage)
	var sec *secrets.Secrets
	if storageSpec.NeedsSecrets() {
		sec, err = planner.LoadSecrets(plan)
		if err != nil {
			return nil, err
		}
		if err := storageSpec.ValidateSecrets(sec); err != nil {
			return nil, err
		}
	}

	workspace, mode, cleanup, err := restoreWorkspaceForRead(req, plan, cfg.Storage, rt, allowTemporary, deps)
	if err != nil {
		return nil, err
	}
	if mode == "temporary" {
		if err := writeRestoreWorkspacePreferences(workspace, cfg.Storage, sec); err != nil {
			cleanup()
			return nil, err
		}
	}

	return &restoreExecutionContext{
		plan:       plan,
		cfg:        &configForRestore{Storage: cfg.Storage},
		workspace:  workspace,
		mode:       mode,
		secrets:    sec,
		dup:        duplicacy.NewWorkspaceSetup(workspace, cfg.Storage, false, deps.NewRunner()),
		cleanup:    cleanup,
		secretPath: plan.Paths.SecretsFile,
	}, nil
}

func validateRestoreRepositoryPrivilege(req *RestoreRequest, cfg localStoragePolicy, rt Env) error {
	if req == nil || req.Command == RestoreCommandPlan {
		return nil
	}
	if !localRepositoryRequiresSudoForStorage(cfg, rt) {
		return nil
	}
	return NewRequestError("%s", presentation.LocalRepositoryRequiresSudoMessage("restore "+req.Command))
}
