package service

import (
	"time"

	"radiosonde-release-service/internal/domain"
)

// Clock 时钟接口，可注入
type Clock interface {
	Now() time.Time
}

// RealClock 真实时钟
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}

// Store 存储接口，所有实现必须线程安全
type Store interface {
	SaveRadiosonde(r domain.Radiosonde) error
	GetRadiosonde(id string) (domain.Radiosonde, bool)
	ListRadiosondes() []domain.Radiosonde

	SaveCalibration(c domain.Calibration) error
	GetLatestCalibration(radiosondeID, sensorType string) (domain.Calibration, bool)

	SaveTask(t domain.MissionTask) error
	GetTask(id string) (domain.MissionTask, bool)
	UpdateTask(t domain.MissionTask) error
	ListTasks() []domain.MissionTask

	SaveAssembly(a domain.AssemblyRecord) error
	GetAssemblyByTask(taskID string) (domain.AssemblyRecord, bool)
	GetActiveAssemblyByRadiosonde(radiosondeID string) (domain.AssemblyRecord, bool)
	DeleteAssembly(taskID string) error

	SaveRecovery(r domain.RecoveryResult) error
	GetRecoveryByTask(taskID string) (domain.RecoveryResult, bool)
}
