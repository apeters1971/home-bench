package protocol

import (
	"strings"
	"time"
)

// Phase identifies the current test stage.
type Phase string

const (
	PhaseIdle           Phase = "idle"
	PhaseSoftwareUnpack Phase = "software_unpack"
	PhaseSoftwareCold   Phase = "software_cold"
	PhaseSoftwareWarm   Phase = "software_warm"
	PhaseGitClone       Phase = "git_clone"
	PhaseUntar          Phase = "untar"
	PhaseCreate         Phase = "create"
	PhaseDelete         Phase = "delete"
	PhaseWriteBW        Phase = "write_bw"
	PhaseReadBW         Phase = "read_bw"
	PhaseReadWrite      Phase = "read_write"
	PhaseRIOPS          Phase = "riops"
	PhaseFinalDelete    Phase = "final_delete"
	PhaseStopped        Phase = "stopped"
)

// RampPercents is the fixed intensity ladder used by every phase.
var RampPercents = []int{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}

const (
	// BandwidthFileSize is the size written/read during bandwidth phases.
	BandwidthFileSize = 64 * 1024 * 1024 // 64 MiB
	// CreateFileSize is the size used during create/delete IOPS phases.
	CreateFileSize = 4096
	// RIOPSFileSize is the sparse file each client uses for random 4 KiB IOPS.
	RIOPSFileSize = 1 << 30 // 1 GiB
	// RIOPSIOSize is the transfer size for random read/write IOPS.
	RIOPSIOSize = 4096
	// RIOPSDurationSteps is how many phase_step_seconds the RIOPS phase runs.
	RIOPSDurationSteps = 5
	// MetricsInterval is the baseline client metrics push period (small fleets).
	MetricsInterval = time.Second
	// MetricsTargetAggregateHz keeps total metrics messages/sec roughly constant
	// as the fleet grows: interval ≈ nClients / MetricsTargetAggregateHz.
	MetricsTargetAggregateHz = 100
	// MetricsIntervalMax caps how slow clients report (still usable charts).
	MetricsIntervalMax = 60 * time.Second
	// UIClientLimit is how many clients the UI snapshot includes (sorted by hostname).
	UIClientLimit = 20
	// HistoryRetention is how long the controller keeps metric samples.
	HistoryRetention = 60 * time.Minute
	// DefaultPhaseStepDuration is the default time spent at each 10% ramp step.
	DefaultPhaseStepDuration = 30 * time.Second
	// DefaultPackageURL is unpacked into <prefix>/<test>/software when software phases run.
	DefaultPackageURL = "https://root.cern/download/root_v6.40.02.Linux-almalinux9.8-x86_64-gcc11.5.tar.gz"
	// DefaultStartupCommand is run from <prefix>/<test>/software (cold then warm).
	DefaultStartupCommand = ". root/bin/thisroot.sh; root -b -q"
	// DefaultGitCloneURL is fetched once by the controller into <prefix>/<test>/software/repo.bundle.
	DefaultGitCloneURL = "https://github.com/cern-eos/eos.git"
	// DefaultUntarURL is downloaded once by the controller into <prefix>/<test>/software/.
	DefaultUntarURL = "https://xrootd.web.cern.ch/download/v6.1.1/xrootd-6.1.1.tar.gz"
	// SoftwareUnpackTimeout bounds download+extract / git clone / untar per client.
	SoftwareUnpackTimeout = 30 * time.Minute
	// SoftwareStartupColdTimeout / WarmTimeout bound cold vs warm startup.
	SoftwareStartupColdTimeout = 600 * time.Second
	SoftwareStartupWarmTimeout = 300 * time.Second
	// SoftwareOpTimeout bounds orchestrator wait for git clone or untar.
	SoftwareOpTimeout = 30 * time.Minute
	// FinalCleanupTimeout bounds waiting for clients to wipe remaining host trees
	// after the paced final-delete ramp (may outlive the step window).
	FinalCleanupTimeout = 30 * time.Minute
	// WSPingInterval is how often ping frames are sent to keep NAT mappings alive.
	WSPingInterval = 20 * time.Second
	// WSReadTimeout is the idle read deadline; refreshed on pong/data.
	WSReadTimeout = 60 * time.Second
	// ClientStaleAfter removes registry entries with no touch for this long.
	ClientStaleAfter = 90 * time.Second
)

// Config is the centrally configured test parameters.
type Config struct {
	TestName           string   `json:"test_name"`
	Prefixes           []string `json:"prefixes"`
	FileCreationRate   float64  `json:"file_creation_rate"`   // files/sec global
	FileDeletionRate   float64  `json:"file_deletion_rate"`   // files/sec global
	FileWriteBandwidth float64  `json:"file_write_bandwidth"` // bytes/sec global
	FileReadBandwidth  float64  `json:"file_read_bandwidth"`  // bytes/sec global
	PhaseStepSeconds   float64  `json:"phase_step_seconds"`   // seconds at each 10% ramp step
	// RandomWriteIOPS / RandomReadIOPS are optional global RIOPS ceilings (ops/s).
	// Zero or unset = unlimited (clients run as fast as possible).
	RandomWriteIOPS float64 `json:"random_write_iops,omitempty"`
	RandomReadIOPS  float64 `json:"random_read_iops,omitempty"`
	PackageURL         string   `json:"package_url"`          // tarball URL for software phases
	StartupCommand     string   `json:"startup_command"`      // shell command run from <prefix>/<test>/software
	GitCloneURL        string   `json:"git_clone_url"`        // optional; controller bundles once, clients clone from software/
	UntarURL           string   `json:"untar_url"`            // optional; controller downloads once, clients tar xvf from software/
	// DisabledPhases lists phases skipped for the next run (UI phase-button toggles).
	// Software unpack/cold/warm and create/delete are always stored as groups.
	DisabledPhases []Phase `json:"disabled_phases,omitempty"`
	// AllowParticipantLoss keeps the run going when a selected client disconnects
	// (default false: any lost participant fails the run). Reconnects with the
	// same client ID may rejoin the active set.
	AllowParticipantLoss bool `json:"allow_participant_loss,omitempty"`
}

// DefaultConfig returns sensible starting values.
func DefaultConfig() Config {
	return Config{
		TestName:           "bench1",
		Prefixes:           []string{"/tmp/homebench"},
		FileCreationRate:   1000,
		FileDeletionRate:   1000,
		FileWriteBandwidth: 500 * 1024 * 1024, // 500 MiB/s
		FileReadBandwidth:  500 * 1024 * 1024,
		PhaseStepSeconds:   DefaultPhaseStepDuration.Seconds(),
		PackageURL:         DefaultPackageURL,
		StartupCommand:     DefaultStartupCommand,
		GitCloneURL:        DefaultGitCloneURL,
		UntarURL:           DefaultUntarURL,
	}
}

// SoftwareEnabled is true when package URL and startup command are both set.
func (c Config) SoftwareEnabled() bool {
	return strings.TrimSpace(c.PackageURL) != "" && strings.TrimSpace(c.StartupCommand) != ""
}

// GitCloneEnabled is true when a git clone URL is configured.
func (c Config) GitCloneEnabled() bool {
	return strings.TrimSpace(c.GitCloneURL) != ""
}

// UntarEnabled is true when an untar archive URL is configured.
func (c Config) UntarEnabled() bool {
	return strings.TrimSpace(c.UntarURL) != ""
}

// PhaseToggleGroup returns the phases that toggle together in the UI.
func PhaseToggleGroup(p Phase) []Phase {
	switch p {
	case PhaseSoftwareUnpack, PhaseSoftwareCold, PhaseSoftwareWarm:
		return []Phase{PhaseSoftwareUnpack, PhaseSoftwareCold, PhaseSoftwareWarm}
	case PhaseCreate, PhaseDelete:
		return []Phase{PhaseCreate, PhaseDelete}
	default:
		return []Phase{p}
	}
}

// PhaseDisabled reports whether p is listed in DisabledPhases.
func (c Config) PhaseDisabled(p Phase) bool {
	for _, d := range c.DisabledPhases {
		if d == p {
			return true
		}
	}
	return false
}

// PhaseSelected is true when the phase is in the configured plan and not disabled.
func (c Config) PhaseSelected(p Phase) bool {
	for _, x := range EffectivePhaseOrder(c) {
		if x == p {
			return !c.PhaseDisabled(p)
		}
	}
	return false
}

// NormalizeDisabledPhases drops unknown entries and expands toggle groups.
func (c *Config) NormalizeDisabledPhases() {
	if c == nil {
		return
	}
	allowed := make(map[Phase]struct{})
	for _, p := range EffectivePhaseOrder(*c) {
		allowed[p] = struct{}{}
	}
	seen := make(map[Phase]struct{})
	out := make([]Phase, 0, len(c.DisabledPhases))
	for _, p := range c.DisabledPhases {
		for _, g := range PhaseToggleGroup(p) {
			if _, ok := allowed[g]; !ok {
				continue
			}
			if _, dup := seen[g]; dup {
				continue
			}
			seen[g] = struct{}{}
			out = append(out, g)
		}
	}
	c.DisabledPhases = out
}

// ActivePhaseOrder is EffectivePhaseOrder minus DisabledPhases.
func ActivePhaseOrder(cfg Config) []Phase {
	cfg.NormalizeDisabledPhases()
	out := make([]Phase, 0, len(EffectivePhaseOrder(cfg)))
	for _, p := range EffectivePhaseOrder(cfg) {
		if !cfg.PhaseDisabled(p) {
			out = append(out, p)
		}
	}
	return out
}

// PhaseStepDuration returns the configured ramp-step length.
func (c Config) PhaseStepDuration() time.Duration {
	if c.PhaseStepSeconds <= 0 {
		return DefaultPhaseStepDuration
	}
	return time.Duration(c.PhaseStepSeconds * float64(time.Second))
}

// MetricsIntervalForClients returns how often each client should push metrics
// so aggregate report rate stays near MetricsTargetAggregateHz.
func MetricsIntervalForClients(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	sec := float64(n) / float64(MetricsTargetAggregateHz)
	d := time.Duration(sec * float64(time.Second))
	if d < MetricsInterval {
		d = MetricsInterval
	}
	if d > MetricsIntervalMax {
		d = MetricsIntervalMax
	}
	// Whole seconds keep chart buckets aligned.
	if d < time.Second {
		return time.Second
	}
	return d.Round(time.Second)
}

// ClientInfo describes a registered client.
type ClientInfo struct {
	ID          string    `json:"id"`
	Hostname    string    `json:"hostname"`
	Prefix      string    `json:"prefix"`
	ConnectedAt time.Time `json:"connected_at"` // when this WS session registered
	LastSeen    time.Time `json:"last_seen"`
	Status      string    `json:"status"`
	Phase       Phase     `json:"phase"`
	Selected    bool      `json:"selected"` // participates in the next/current run
}

// MetricSample is observed IO from a client since the previous metrics push.
type MetricSample struct {
	ClientID   string    `json:"client_id"`
	Timestamp  time.Time `json:"timestamp"`
	Phase      Phase     `json:"phase"`
	Percent    int       `json:"percent"`
	ReadOps    int64     `json:"read_ops"`
	WriteOps   int64     `json:"write_ops"`
	DeleteOps  int64     `json:"delete_ops"`
	CreateOps  int64     `json:"create_ops"`
	ReadBytes  int64     `json:"read_bytes"`
	WriteBytes int64     `json:"write_bytes"`
	// GitFiles / UntarFiles are regular files produced by successful git/untar phases
	// in this metrics window (not rate-normalized on the controller).
	GitFiles   int64 `json:"git_files,omitempty"`
	UntarFiles int64 `json:"untar_files,omitempty"`
	// IntervalSec is the reporting window this sample covers (for rate normalization).
	IntervalSec float64 `json:"interval_sec,omitempty"`
	// Latency deltas since the previous metrics push (bucket counts).
	Latencies LatencySet `json:"latencies"`
}

// RunTotals is cumulative work observed during the current (or last) run.
type RunTotals struct {
	Created    int64 `json:"created"`     // create-phase files
	Deleted    int64 `json:"deleted"`     // delete-phase files
	ReadBytes  int64 `json:"read_bytes"`  // bytes read (BW / R+W)
	WriteBytes int64 `json:"write_bytes"` // bytes written (create + BW / R+W)
	GitFiles   int64 `json:"git_files"`   // files present after git clone
	UntarFiles int64 `json:"untar_files"` // files present after tar extract
}

// AggregatedSample is the controller-side sum across clients for one second.
type AggregatedSample struct {
	Timestamp  time.Time `json:"timestamp"`
	ReadIOPS   float64   `json:"read_iops"`
	WriteIOPS  float64   `json:"write_iops"`
	ReadBps    float64   `json:"read_bps"`
	WriteBps   float64   `json:"write_bps"`
	CreateIOPS float64   `json:"create_iops"`
	DeleteIOPS float64   `json:"delete_iops"`
}

// PhaseCommand tells clients what to execute.
type PhaseCommand struct {
	Phase          Phase   `json:"phase"`
	Percent        int     `json:"percent"`
	Duration       float64 `json:"duration_sec"` // 0 = run until complete / until stop
	Rate           float64 `json:"rate"`         // ops/sec or bytes/sec depending on phase
	ReadRate       float64 `json:"read_rate"`    // bytes/sec for read side of read_write
	TestName       string  `json:"test_name"`
	Prefix         string  `json:"prefix"`
	FileSize       int64   `json:"file_size"`
	StartIndex     int64   `json:"start_index"` // for create: starting file index
	CountHint      int64   `json:"count_hint"`  // expected files for delete/bw phases
	PackageURL     string  `json:"package_url,omitempty"`
	StartupCommand string  `json:"startup_command,omitempty"`
	GitCloneURL    string  `json:"git_clone_url,omitempty"`
	UntarURL       string  `json:"untar_url,omitempty"`
	// ForceCleanup (final_delete): wipe the host tree completely, ignoring the rate window.
	ForceCleanup bool `json:"force_cleanup,omitempty"`
}

// Envelope is the WebSocket / HTTP message wrapper.
type Envelope struct {
	Type string `json:"type"`
	// Client -> Controller
	Register *RegisterMsg `json:"register,omitempty"`
	Metrics  *MetricSample `json:"metrics,omitempty"`
	Status   *StatusMsg    `json:"status,omitempty"`
	// Controller -> Client
	Welcome *WelcomeMsg   `json:"welcome,omitempty"`
	Command *PhaseCommand `json:"command,omitempty"`
	Stop    *StopMsg      `json:"stop,omitempty"`
	Config  *Config       `json:"config,omitempty"`
	// MetricsIntervalSec tells clients how often to push metrics (scaled with fleet size).
	MetricsIntervalSec float64 `json:"metrics_interval_sec,omitempty"`
}

type RegisterMsg struct {
	Hostname string `json:"hostname"`
	ID       string `json:"id,omitempty"`
}

type WelcomeMsg struct {
	ClientID           string  `json:"client_id"`
	Prefix             string  `json:"prefix"`
	Config             Config  `json:"config"`
	MetricsIntervalSec float64 `json:"metrics_interval_sec,omitempty"`
}

type StatusMsg struct {
	ClientID string `json:"client_id"`
	Status   string `json:"status"`
	Phase    Phase  `json:"phase"`
	Percent  int    `json:"percent"`
	Detail   string `json:"detail,omitempty"`
	Files    int64  `json:"files,omitempty"`
}

type StopMsg struct {
	Cleanup bool `json:"cleanup"`
}

// PhaseSpan marks when a major test phase was active (for chart overlays).
type PhaseSpan struct {
	Phase Phase      `json:"phase"`
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end,omitempty"` // nil = still open
}

// UIState is the snapshot served to the Web UI.
type UIState struct {
	Config              Config             `json:"config"`
	Clients             []ClientInfo       `json:"clients"`
	Running             bool               `json:"running"`
	Phase               Phase              `json:"phase"`
	Percent             int                `json:"percent"`
	StartedAt           *time.Time         `json:"started_at,omitempty"`
	ElapsedSec          float64            `json:"elapsed_sec"`
	// StartupSec is max(connected_at)-min(connected_at) across currently connected clients.
	StartupSec         float64            `json:"startup_sec"`
	History             []AggregatedSample `json:"history"`
	Latencies           LatencySet         `json:"latencies"`
	LatencyEdgesUs      []float64          `json:"latency_edges_us"`
	LatencyLongEdgesUs  []float64          `json:"latency_long_edges_us"`
	LatencySoftwareEdgesUs []float64       `json:"latency_software_edges_us"`
	PhaseSpans          []PhaseSpan        `json:"phase_spans"`
	PhaseOrder          []Phase            `json:"phase_order"`
	StatusText         string             `json:"status_text"`
	ClientCount        int                `json:"client_count"`
	ClientsShown       int                `json:"clients_shown"` // len(Clients); capped by UIClientLimit
	ParticipantCount   int                `json:"participant_count"`
	SelectedAll        bool               `json:"selected_all"` // every connected client is selected
	ControllerHostname string             `json:"controller_hostname"`
	Totals             RunTotals          `json:"totals"`
}

// PhaseOrder is the base sequence of a full run (without optional software phases).
var PhaseOrder = []Phase{
	PhaseCreate,
	PhaseDelete,
	PhaseWriteBW,
	PhaseReadBW,
	PhaseReadWrite,
	PhaseRIOPS,
	PhaseFinalDelete,
}

// EffectivePhaseOrder includes optional software / git / untar phases when configured.
func EffectivePhaseOrder(cfg Config) []Phase {
	out := make([]Phase, 0, len(PhaseOrder)+5)
	if cfg.SoftwareEnabled() {
		out = append(out, PhaseSoftwareUnpack, PhaseSoftwareCold, PhaseSoftwareWarm)
	}
	if cfg.GitCloneEnabled() {
		out = append(out, PhaseGitClone)
	}
	if cfg.UntarEnabled() {
		out = append(out, PhaseUntar)
	}
	out = append(out, PhaseOrder...)
	return out
}

func PhaseLabel(p Phase) string {
	switch p {
	case PhaseIdle:
		return "Idle"
	case PhaseSoftwareUnpack:
		return "Software Unpack"
	case PhaseSoftwareCold:
		return "Software Cold"
	case PhaseSoftwareWarm:
		return "Software Warm"
	case PhaseGitClone:
		return "Git Clone"
	case PhaseUntar:
		return "Untar"
	case PhaseCreate:
		return "Create"
	case PhaseDelete:
		return "Delete"
	case PhaseWriteBW:
		return "Write BW"
	case PhaseReadBW:
		return "Read BW"
	case PhaseReadWrite:
		return "Read+Write"
	case PhaseRIOPS:
		return "RIOPS"
	case PhaseFinalDelete:
		return "Final Delete"
	case PhaseStopped:
		return "Stopped"
	default:
		return string(p)
	}
}
