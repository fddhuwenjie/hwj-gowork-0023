package domain

import (
	"time"
)

// 任务状态
const (
	TaskStatusCreated   = "created"
	TaskStatusAssembled = "assembled"
	TaskStatusReleased  = "released"
	TaskStatusCompleted = "completed"
)

// 探空仪状态（冗余字段，仅用于快速展示，实际可用性由任务和校验动态推导）
const (
	RadiosondeStatusAvailable = "available"
	RadiosondeStatusOccupied  = "occupied"
	RadiosondeStatusRetired   = "retired"
)

// 校验结果
const (
	CalibrationResultPassed = "passed"
	CalibrationResultFailed = "failed"
)

// 传感器类型
const (
	SensorTemperature = "temperature"
	SensorHumidity    = "humidity"
	SensorPressure    = "pressure"
)

// Radiosonde 探空仪
type Radiosonde struct {
	ID           string `json:"id"`
	Model        string `json:"model"`
	SerialNumber string `json:"serial_number"`
	Status       string `json:"status"`
}

// Calibration 传感器校验记录
type Calibration struct {
	RadiosondeID string    `json:"radiosonde_id"`
	SensorType   string    `json:"sensor_type"`
	CalibratedAt time.Time `json:"calibrated_at"`
	ValidUntil   time.Time `json:"valid_until"`
	Result       string    `json:"result"`
}

// MissionTask 放球任务
type MissionTask struct {
	ID                string     `json:"id"`
	WindowStart       time.Time  `json:"window_start"`
	WindowEnd         time.Time  `json:"window_end"`
	Status            string     `json:"status"`
	ActualReleaseTime *time.Time `json:"actual_release_time,omitempty"`
}

// AssemblyRecord 装配记录
type AssemblyRecord struct {
	TaskID        string    `json:"task_id"`
	RadiosondeID  string    `json:"radiosonde_id"`
	AssembledAt   time.Time `json:"assembled_at"`
}

// RecoveryResult 回收结果
type RecoveryResult struct {
	TaskID          string     `json:"task_id"`
	RadiosondeID    string     `json:"radiosonde_id"`
	RecoveryTime    time.Time  `json:"recovery_time"`
	TelemetryEndTime time.Time `json:"telemetry_end_time"`
	Success         bool       `json:"success"`
}
