// Package state defines the JSON document visord pushes to clients.
// It is the contract between the daemon and any UI: change it deliberately.
package state

// State is one snapshot, sent as a single NDJSON line with Type "state".
type State struct {
	Type     string    `json:"type"`
	Time     int64     `json:"time"`
	Host     string    `json:"host"`
	CPU      CPU       `json:"cpu"`
	GPU      GPU       `json:"gpu"`
	Power    Power     `json:"power"`
	Net      Net       `json:"net"`
	TS       Tailscale `json:"tailscale"`
	Quota    Quota     `json:"quota"`
	Findings []Finding `json:"findings"`
}

// Result answers an action request, sent as an NDJSON line with Type "result".
type Result struct {
	Type   string `json:"type"`
	Action string `json:"action"`
	Arg    string `json:"arg"`
	OK     bool   `json:"ok"`
	Output string `json:"output"`
}

type Proc struct {
	PID   int     `json:"pid"`
	Name  string  `json:"name"`
	CPU   float64 `json:"cpu"` // % of one core
	RSSMB int64   `json:"rss_mb"`
}

type PSI struct {
	CPU float64 `json:"cpu"` // "some" avg10, %
	Mem float64 `json:"mem"`
	IO  float64 `json:"io"`
}

type CPU struct {
	Usage      float64 `json:"usage"`  // % of all cores
	IOWait     float64 `json:"iowait"` // %
	Cores      int     `json:"cores"`
	FreqMHz    int64   `json:"freq_mhz"` // average across cores
	MaxFreqMHz int64   `json:"max_freq_mhz"`
	TempC      float64 `json:"temp_c"` // k10temp Tctl
	Driver     string  `json:"driver"`
	EPP        string  `json:"epp"`
	Profile    string  `json:"profile"`
	PSI        PSI     `json:"psi"`
	MemUsedPct float64 `json:"mem_used_pct"`
	SwapUsedMB int64   `json:"swap_used_mb"`
	Top        []Proc  `json:"top"`
}

type GPUProc struct {
	PID   int     `json:"pid"`
	Name  string  `json:"name"`
	Busy  float64 `json:"busy"` // % gfx+compute engine time
	MemMB int64   `json:"mem_mb"`
}

type GPU struct {
	Busy    float64   `json:"busy"`
	GTTMB   int64     `json:"gtt_mb"`
	VRAMMB  int64     `json:"vram_mb"`
	TempC   float64   `json:"temp_c"`
	PowerW  float64   `json:"power_w"` // amdgpu PPT; on an APU this is the whole SoC
	SclkMHz int64     `json:"sclk_mhz"`
	Top     []GPUProc `json:"top"`
}

type Power struct {
	OnAC       bool    `json:"on_ac"`
	HasBattery bool    `json:"has_battery"`
	BatteryPct int64   `json:"battery_pct"`
	BatStatus  string  `json:"bat_status"`
	DrawW      float64 `json:"draw_w"` // battery discharge rate; 0 on AC
}

// Check is one layer of the connectivity ladder.
type Check struct {
	Name   string  `json:"name"`
	OK     bool    `json:"ok"`
	RTTms  float64 `json:"rtt_ms,omitempty"`
	Detail string  `json:"detail,omitempty"`
}

type Net struct {
	Iface   string  `json:"iface"`
	Gateway string  `json:"gateway"`
	Checks  []Check `json:"checks"`
	Verdict string  `json:"verdict"`
	Online  bool    `json:"online"`
	Updated int64   `json:"updated"`
}

type Peer struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	OS         string `json:"os"`
	Online     bool   `json:"online"`
	ExitNode   bool   `json:"exit_node"`   // currently in use
	ExitOption bool   `json:"exit_option"` // offers itself as exit node
	Relay      string `json:"relay"`
	Direct     bool   `json:"direct"`
}

type Tailscale struct {
	Available bool     `json:"available"`
	Backend   string   `json:"backend"` // Running / Stopped / NeedsLogin
	Self      string   `json:"self"`
	SelfIP    string   `json:"self_ip"`
	Tailnet   string   `json:"tailnet"`
	Health    []string `json:"health"`
	Peers     []Peer   `json:"peers"`
	Error     string   `json:"error,omitempty"`
}

// Quota is LLM usage headroom, read from the router's /admin/quota.
type Quota struct {
	Available bool           `json:"available"`
	Error     string         `json:"error,omitempty"`
	Stale     bool           `json:"stale"` // last fetch failed; values are from an earlier one
	Updated   int64          `json:"updated"`
	Accounts  []QuotaAccount `json:"accounts"`
}

// QuotaAccount is one credential. Subscription accounts have time windows;
// metered ones have a dollar balance and a daily budget window.
type QuotaAccount struct {
	Provider   string        `json:"provider"`
	Label      string        `json:"label"` // short, human: no key material, no file names
	Kind       string        `json:"kind"`  // subscription | metered
	Stale      bool          `json:"stale"`
	Limiting   string        `json:"limiting,omitempty"`
	BalanceUSD *float64      `json:"balance_usd,omitempty"`
	Windows    []QuotaWindow `json:"windows"`
}

type QuotaWindow struct {
	Name         string   `json:"name"`
	Used         float64  `json:"used"` // 0..1
	ResetsAt     int64    `json:"resets_at"`
	Status       string   `json:"status,omitempty"`
	RemainingUSD *float64 `json:"remaining_usd,omitempty"`
	LimitUSD     *float64 `json:"limit_usd,omitempty"`
}

// Finding is a plain-language diagnosis. Level is ok | info | warn | bad.
type Finding struct {
	Level string `json:"level"`
	Area  string `json:"area"`
	Text  string `json:"text"`
}
