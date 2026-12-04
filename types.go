// Package nct implements the historical node.pine and complex.pine engines.
package nct

import "time"

// Mode identifies the Pine entry point and counting library.
type Mode string

const (
	// NodeMode uses Lib_NCT/1, including its logarithmic count.
	NodeMode Mode = "node"
	// ComplexMode uses nLib_Range_ex_2_developer/10 and Complex backtesting.
	ComplexMode Mode = "complex"
	// DefaultMode is used when no counting mode is specified.
	DefaultMode = ComplexMode
)

// NumericMode identifies the comparison and display rounding behavior.
type NumericMode string

const (
	// TradingView uses Pine float comparison precision and native half rounding.
	TradingView NumericMode = "tradingview"
	// PineTS uses the display rounding of the tested PineTS 0.13.1.
	PineTS NumericMode = "pinets"
)

// Bar is a completed candle. Time is its opening time in Unix milliseconds.
type Bar struct {
	Time  int64   `json:"time"`
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
}

// Node uses the reference names for both directions. HighNode is a low pivot
// for a downward node.
type Node struct {
	IndexPreNode        int     `json:"index_pre_node"`
	IndexNode           int     `json:"index_node"`
	IndexCorrection     int     `json:"index_correction"`
	NumberNode          int     `json:"number_node"`
	LowPreNode          float64 `json:"low_pre_node"`
	HighNode            float64 `json:"high_node"`
	LowCorrection       float64 `json:"low_correction"`
	AmountCorrection    float64 `json:"amount_correction"`
	logAmountCorrection float64
	TimePreNode         int64 `json:"time_pre_node"`
	TimeNode            int64 `json:"time_node"`
	TimeCorrection      int64 `json:"time_correction"`
}

// Settings contains the inputs affecting node counting and Complex results.
type Settings struct {
	Mode               Mode        `json:"mode"`
	NumericMode        NumericMode `json:"numeric_mode"`
	StartPoint         int         `json:"start_point"`
	EndPoint           int         `json:"end_point"`
	EndTime            *int64      `json:"end_time,omitempty"`
	Symmetry           bool        `json:"symmetry"`
	Logarithmic        bool        `json:"logarithmic"`
	Pattern            int64       `json:"pattern"`
	Buy                bool        `json:"buy"`
	Sell               bool        `json:"sell"`
	CorrectionEnabled  [7]bool     `json:"correction_enabled"`
	CorrectionPercent  [7]float64  `json:"correction_percent"`
	MinCandles         [7]int      `json:"min_candles"`
	RatioBefore        bool        `json:"ratio_before"`
	RatioBeforePercent float64     `json:"ratio_before_percent"`
	RatioLast          bool        `json:"ratio_last"`
	RatioLastPercent   float64     `json:"ratio_last_percent"`
	Advanced           bool        `json:"advanced"`
	AdvancedRules      string      `json:"advanced_rules"`
	SymmetryFilter     bool        `json:"symmetry_filter"`
	Sharp              bool        `json:"sharp"`
	MaxSpanEnabled     bool        `json:"max_span_enabled"`
	MaxSpan            float64     `json:"max_span"`
	Deposit            float64     `json:"deposit"`
	Risk               float64     `json:"risk"`
	FreeRisk           float64     `json:"free_risk"`
	Reward             float64     `json:"reward"`
}

// DefaultSettings returns the computational defaults of the selected Pine script.
// An empty mode selects DefaultMode.
func DefaultSettings(mode Mode) Settings {
	if mode == "" {
		mode = DefaultMode
	}
	s := Settings{
		Mode: mode, NumericMode: TradingView, StartPoint: 2200, Symmetry: true,
		Pattern: 121, Buy: true, Sell: true,
		CorrectionEnabled: [7]bool{true, true, true},
		CorrectionPercent: [7]float64{50, 50, 50, 50, 50, 50, 50},
		MinCandles:        [7]int{30, 30, 30}, RatioBefore: true, RatioBeforePercent: 40,
		RatioLast: true, RatioLastPercent: 50, SymmetryFilter: true, MaxSpanEnabled: true,
		MaxSpan: 20, Deposit: 100, Risk: 5, FreeRisk: 150, Reward: 1,
	}
	if mode == NodeMode {
		end := time.Date(2021, 1, 20, 0, 0, 0, 0, time.UTC).UnixMilli()
		s.EndTime = &end
		s.Logarithmic = true
	}
	return s
}

// Direction is the orientation of a node or simulated position.
type Direction int

const (
	// Up is the upward node or buy side.
	Up Direction = 1
	// Down is the downward node or sell side.
	Down Direction = -1
)

// Position is a hypothetical position produced by complex.pine.
type Position struct {
	Side            Direction `json:"side"`
	EntryBar        int       `json:"entry_bar"`
	IndexNode       int       `json:"index_node"`
	IndexCorrection int       `json:"index_correction"`
	Entry           float64   `json:"entry"`
	Stop            float64   `json:"stop"`
	Target          float64   `json:"target"`
	Amount          float64   `json:"amount"`
	Closed          bool      `json:"closed"`
	FreeRisk        bool      `json:"free_risk"`
	Nodes           []Node    `json:"nodes"`
}

// Exit records a simulated TP, SL or FR occurrence in Pine processing order.
type Exit struct {
	Bar      int    `json:"bar"`
	Position int    `json:"position"`
	Kind     string `json:"kind"`
}

// Statistics contains the Complex chart's simulated counters and display values.
type Statistics struct {
	ProfitState string   `json:"profit_state,omitempty"`
	TP          int      `json:"tp"`
	SL          int      `json:"sl"`
	FR          int      `json:"fr"`
	Profit      *float64 `json:"profit"`
	WinRate     *float64 `json:"win_rate"`
}

// Snapshot contains a copy of the active nodes and the simulated positions.
type Snapshot struct {
	Index      int         `json:"index"`
	Time       int64       `json:"time"`
	Up         []Node      `json:"up"`
	Down       []Node      `json:"down"`
	Positions  []Position  `json:"positions"`
	Exits      []Exit      `json:"exits"`
	Statistics *Statistics `json:"statistics,omitempty"`
}
