// Package model holds shared chamber etch switching and interlock domain types.
package model

import "time"

// RoomID identifies a recipe or physics room on the etch line.
type RoomID string

// EnergyMeV is etch energy in mega-electron-volts.
type EnergyMeV float64

// EtchlineID identifies a switchable etch transport path.
type EtchlineID string

// SessionID identifies one recipe delivery session.
type SessionID string

// EtchPhase is the etch switching finite-state machine phase.
type EtchPhase string

const (
	EtchIdle     EtchPhase = "idle"
	EtchStandby  EtchPhase = "standby"
	EtchPrep     EtchPhase = "prep"
	EtchOn       EtchPhase = "on"
	EtchSwitch   EtchPhase = "switch"
	EtchFault    EtchPhase = "fault"
)

// ChamberMode is the overall chamber operating mode.
type ChamberMode string

const (
	ChamberModeOff      ChamberMode = "off"
	ChamberModeStandby  ChamberMode = "standby"
	ChamberModeTreat    ChamberMode = "treat"
	ChamberModePhysics  ChamberMode = "physics"
	ChamberModeInterlock ChamberMode = "interlock"
)

// RFPhase tracks microwave amplifier chain lifecycle.
type RFPhase string

const (
	RFIdle    RFPhase = "idle"
	RFWarmup  RFPhase = "warmup"
	RFReady   RFPhase = "ready"
	RFDeliver RFPhase = "deliver"
	RFFault   RFPhase = "fault"
)

// AlarmSeverity classifies operator-facing alarms.
type AlarmSeverity string

const (
	SeverityInfo     AlarmSeverity = "info"
	SeverityWarn     AlarmSeverity = "warn"
	SeverityCritical AlarmSeverity = "critical"
)

// ProfileSample is one etch profile monitor reading along a leaf row.
type ProfileSample struct {
	RowID    string    `json:"rowId"`
	LeafID   string    `json:"leafId"`
	Position float64   `json:"positionMm"`
	PlasmaRate float64   `json:"plasmaRateGyMin"`
	Quality  float64   `json:"quality"`
	At       time.Time `json:"at"`
	Source   string    `json:"source"`
}

// LeafPosition is one multileaf matcher leaf setting.
type LeafPosition struct {
	LeafID     string  `json:"leafId"`
	Bank       string  `json:"bank"`
	PositionMM float64 `json:"positionMm"`
}

// EtchProfile aggregates leaf positions and plasma rate samples for one room.
type EtchProfile struct {
	RoomID      RoomID                   `json:"roomId"`
	Leaves      map[string]LeafPosition    `json:"leaves"`
	Samples     map[string]ProfileSample   `json:"samples"`
	MeanPlasmaGy  float64                  `json:"meanPlasmaGyMin"`
	EnergyMeV   EnergyMeV                `json:"energyMeV"`
	UpdatedAt   time.Time                `json:"updatedAt"`
}

// EtchProfileSnapshot is a deep-copied view of all etch profiles.
type EtchProfileSnapshot struct {
	Profiles   map[RoomID]EtchProfile `json:"profiles"`
	CapturedAt time.Time              `json:"capturedAt"`
	Mode       ChamberMode              `json:"mode"`
	ChamberID    string                 `json:"chamberId"`
	ActiveRoom RoomID                 `json:"activeRoom"`
}

// EtchCommand requests etch delivery on a room/energy combination.
type EtchCommand struct {
	SessionID SessionID `json:"sessionId"`
	RoomID    RoomID    `json:"roomId"`
	EnergyMeV EnergyMeV `json:"energyMeV"`
	PlasmaGy    float64   `json:"plasmaGy"`
	RateGyMin float64   `json:"rateGyMin"`
	IssuedAt  time.Time `json:"issuedAt"`
	Operator  string    `json:"operator"`
}

// EtchResult records whether a etch-on side effect was emitted.
type EtchResult struct {
	SessionID   SessionID `json:"sessionId"`
	Phase       EtchPhase `json:"phase"`
	DeliveredGy float64   `json:"deliveredGy"`
	Emitted     bool      `json:"emitted"`
	Cancelled   bool      `json:"cancelled"`
	Message     string    `json:"message"`
	CompletedAt time.Time `json:"completedAt"`
}

// SwitchRequest asks the etch FSM to advance a phase.
type SwitchRequest struct {
	Etchline EtchlineID `json:"etchline"`
	From     EtchPhase  `json:"from"`
	To       EtchPhase  `json:"to"`
	RoomID   RoomID     `json:"roomId"`
	EnergyMeV EnergyMeV `json:"energyMeV"`
	Operator string     `json:"operator"`
	At       time.Time  `json:"at"`
}

// SwitchResult reports FSM outcome and whether etch-on was side-effected.
type SwitchResult struct {
	Etchline    EtchlineID `json:"etchline"`
	Phase       EtchPhase  `json:"phase"`
	Accepted    bool       `json:"accepted"`
	EtchEmitted bool       `json:"etchEmitted"`
	Reason      string     `json:"reason"`
}

// RFStatus describes microwave chain health.
type RFStatus struct {
	Phase       RFPhase   `json:"phase"`
	FrequencyMHz float64  `json:"frequencyMHz"`
	PowerKW     float64   `json:"powerKw"`
	ForwardW    float64   `json:"forwardW"`
	ReflectedW  float64   `json:"reflectedW"`
	Online      bool      `json:"online"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// MagnetState is one bending or steering magnet reading.
type MagnetState struct {
	MagnetID   string    `json:"magnetId"`
	FieldT     float64   `json:"fieldT"`
	CurrentA   float64   `json:"currentA"`
	Quenched   bool      `json:"quenched"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// PlasmaReading is a chamber or ionization monitor sample.
type PlasmaReading struct {
	ChamberID string    `json:"chamberId"`
	RoomID    RoomID    `json:"roomId"`
	PlasmaGy    float64   `json:"plasmaGy"`
	RateGyMin float64   `json:"rateGyMin"`
	At        time.Time `json:"at"`
}

// RecipeWindow defines a process-clock bounded delivery interval.
type RecipeWindow struct {
	SessionID SessionID     `json:"sessionId"`
	RoomID    RoomID        `json:"roomId"`
	OpenedAt  time.Time     `json:"openedAt"`
	Duration  time.Duration `json:"duration"`
	MaxPlasmaGy float64       `json:"maxPlasmaGy"`
	Closed    bool          `json:"closed"`
}

// AlarmEvent is an operator console notification.
type AlarmEvent struct {
	ID        string        `json:"id"`
	Code      string        `json:"code"`
	Severity  AlarmSeverity `json:"severity"`
	Message   string        `json:"message"`
	ChamberID   string        `json:"chamberId"`
	RaisedAt  time.Time     `json:"raisedAt"`
	ClearedAt *time.Time    `json:"clearedAt,omitempty"`
	Active    bool          `json:"active"`
}

// TelemetryPoint is a single time-series sample for dashboards.
type TelemetryPoint struct {
	Metric string    `json:"metric"`
	Value  float64   `json:"value"`
	Tags   []string  `json:"tags"`
	At     time.Time `json:"at"`
}

// ChamberStatus is the consolidated operator status payload.
type ChamberStatus struct {
	ChamberID       string              `json:"chamberId"`
	Mode          ChamberMode           `json:"mode"`
	EtchPhase     EtchPhase           `json:"etchPhase"`
	RF            RFStatus            `json:"rf"`
	ActiveRoom    RoomID              `json:"activeRoom"`
	Profile       EtchProfileSnapshot `json:"profile"`
	InterlockOK   bool                `json:"interlockOk"`
	ActiveAlarms  int                 `json:"activeAlarms"`
	DeliveredGy   float64             `json:"deliveredGy"`
	WindowOpen    bool                `json:"windowOpen"`
	UpdatedAt     time.Time           `json:"updatedAt"`
}

// InterlockDecision is the result of a pre-etch safety evaluation.
type InterlockDecision struct {
	Allowed bool     `json:"allowed"`
	Reasons []string `json:"reasons"`
	Code    string   `json:"code"`
}

// PathLease represents exclusive ownership of the etch path coordinator.
type PathLease struct {
	SessionID SessionID `json:"sessionId"`
	Holder    string    `json:"holder"`
	Acquired  time.Time `json:"acquired"`
	Expires   time.Time `json:"expires"`
}

// RFDriveReading is a high-power microwave source telemetry point.
type RFDriveReading struct {
	UnitID     string    `json:"unitId"`
	EtchCurrentA float64 `json:"etchCurrentA"`
	BodyTempC  float64   `json:"bodyTempC"`
	Online     bool      `json:"online"`
	At         time.Time `json:"at"`
}

// SteeringVector is a etch steering coil correction.
type SteeringVector struct {
	CoilID   string  `json:"coilId"`
	OffsetX  float64 `json:"offsetX"`
	OffsetY  float64 `json:"offsetY"`
	Gain     float64 `json:"gain"`
}
