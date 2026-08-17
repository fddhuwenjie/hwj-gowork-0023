package service

import (
	"sort"
	"sync"
	"time"

	"radiosonde-release-service/internal/domain"
)

// Service 业务逻辑层，所有公开方法加锁以保证原子性
type Service struct {
	mu    sync.Mutex
	store Store
	clock Clock
}

func NewService(store Store, clock Clock) *Service {
	return &Service{
		store: store,
		clock: clock,
	}
}

// RegisterRadiosonde 登记探空仪
func (s *Service) RegisterRadiosonde(r domain.Radiosonde) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if r.ID == "" {
		return domain.ErrInvalidRadiosondeID
	}
	if r.Status == "" {
		r.Status = domain.RadiosondeStatusAvailable
	}
	return s.store.SaveRadiosonde(r)
}

// RegisterCalibration 登记传感器校验
func (s *Service) RegisterCalibration(c domain.Calibration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.store.GetRadiosonde(c.RadiosondeID); !ok {
		return domain.ErrRadiosondeNotFound
	}
	return s.store.SaveCalibration(c)
}

// CreateMissionTask 创建放球任务
func (s *Service) CreateMissionTask(t domain.MissionTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if t.ID == "" {
		return domain.ErrInvalidTaskID
	}
	if t.Status == "" {
		t.Status = domain.TaskStatusCreated
	}
	return s.store.SaveTask(t)
}

// AssembleRadiosonde 为任务装配探空仪
func (s *Service) AssembleRadiosonde(taskID, radiosondeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.store.GetTask(taskID)
	if !ok {
		return domain.ErrTaskNotFound
	}
	if task.Status != domain.TaskStatusCreated {
		return domain.ErrInvalidTaskState
	}

	radiosonde, ok := s.store.GetRadiosonde(radiosondeID)
	if !ok {
		return domain.ErrRadiosondeNotFound
	}
	if radiosonde.Status != domain.RadiosondeStatusAvailable {
		return domain.ErrRadiosondeOccupied
	}

	// 检查传感器校验
	now := s.clock.Now()
	requiredSensors := []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure}
	for _, sensor := range requiredSensors {
		cal, ok := s.store.GetLatestCalibration(radiosondeID, sensor)
		if !ok || cal.Result != domain.CalibrationResultPassed || !cal.ValidUntil.After(now) {
			return domain.ErrSensorCalibrationFailed
		}
	}

	// 检查设备是否已被其他未结束任务占用
	if _, exists := s.store.GetActiveAssemblyByRadiosonde(radiosondeID); exists {
		return domain.ErrRadiosondeOccupied
	}

	// 更新任务状态
	task.Status = domain.TaskStatusAssembled
	if err := s.store.UpdateTask(task); err != nil {
		return err
	}

	// 更新探空仪状态
	radiosonde.Status = domain.RadiosondeStatusOccupied
	if err := s.store.SaveRadiosonde(radiosonde); err != nil {
		// 回滚任务状态
		task.Status = domain.TaskStatusCreated
		_ = s.store.UpdateTask(task)
		return err
	}

	// 保存装配记录
	assembly := domain.AssemblyRecord{
		TaskID:       taskID,
		RadiosondeID: radiosondeID,
		AssembledAt:  now,
	}
	if err := s.store.SaveAssembly(assembly); err != nil {
		// 回滚
		task.Status = domain.TaskStatusCreated
		_ = s.store.UpdateTask(task)
		radiosonde.Status = domain.RadiosondeStatusAvailable
		_ = s.store.SaveRadiosonde(radiosonde)
		return err
	}
	return nil
}

// CancelAssembly 撤销装配
// 装配记录、设备占用与任务状态三处一起恢复到装配前，窗口内外行为一致，
// 不允许出现设备已释放、装配记录已删但任务仍停留在 assembled 的半成功状态。
func (s *Service) CancelAssembly(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.store.GetTask(taskID)
	if !ok {
		return domain.ErrTaskNotFound
	}
	if task.Status != domain.TaskStatusAssembled {
		return domain.ErrInvalidTaskState
	}

	assembly, ok := s.store.GetAssemblyByTask(taskID)
	if !ok {
		return domain.ErrNoAssemblyRecord
	}
	radiosonde, ok := s.store.GetRadiosonde(assembly.RadiosondeID)
	if !ok {
		return domain.ErrRadiosondeNotFound
	}

	// 删除装配记录
	if err := s.store.DeleteAssembly(taskID); err != nil {
		return err
	}
	// 释放设备
	radiosonde.Status = domain.RadiosondeStatusAvailable
	if err := s.store.SaveRadiosonde(radiosonde); err != nil {
		return err
	}
	// 任务状态回退（窗口内外一致，均回到 created）
	task.Status = domain.TaskStatusCreated
	if err := s.store.UpdateTask(task); err != nil {
		return err
	}
	return nil
}

// ReleaseTask 放行确认
func (s *Service) ReleaseTask(taskID string, releaseTime time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.store.GetTask(taskID)
	if !ok {
		return domain.ErrTaskNotFound
	}
	if task.Status != domain.TaskStatusAssembled {
		return domain.ErrInvalidTaskState
	}

	// 检查放行时间窗口
	if releaseTime.Before(task.WindowStart) || releaseTime.After(task.WindowEnd) {
		assembly, ok := s.store.GetAssemblyByTask(taskID)
		if !ok {
			return domain.ErrNoAssemblyRecord
		}
		radiosonde, ok := s.store.GetRadiosonde(assembly.RadiosondeID)
		if !ok {
			return domain.ErrRadiosondeNotFound
		}
		if err := s.store.DeleteAssembly(taskID); err != nil {
			return err
		}
		radiosonde.Status = domain.RadiosondeStatusAvailable
		if err := s.store.SaveRadiosonde(radiosonde); err != nil {
			return err
		}
		task.Status = domain.TaskStatusCreated
		if err := s.store.UpdateTask(task); err != nil {
			return err
		}
		return domain.ErrReleaseTimeOutsideWindow
	}

	task.Status = domain.TaskStatusReleased
	task.ActualReleaseTime = &releaseTime
	return s.store.UpdateTask(task)
}

// RecoverTask 记录回收结果
func (s *Service) RecoverTask(taskID string, recovery domain.RecoveryResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.store.GetTask(taskID)
	if !ok {
		return domain.ErrTaskNotFound
	}
	if task.Status != domain.TaskStatusReleased {
		return domain.ErrInvalidTaskState
	}

	if _, exists := s.store.GetRecoveryByTask(taskID); exists {
		return domain.ErrRecoveryAlreadyExists
	}

	assembly, ok := s.store.GetAssemblyByTask(taskID)
	if !ok {
		return domain.ErrNoAssemblyRecord
	}

	// 保存回收结果
	recovery.TaskID = taskID
	recovery.RadiosondeID = assembly.RadiosondeID
	if err := s.store.SaveRecovery(recovery); err != nil {
		return err
	}

	// 更新任务状态
	task.Status = domain.TaskStatusCompleted
	if err := s.store.UpdateTask(task); err != nil {
		return err
	}

	// 释放设备
	radiosonde, ok := s.store.GetRadiosonde(assembly.RadiosondeID)
	if ok {
		if recovery.Success {
			radiosonde.Status = domain.RadiosondeStatusAvailable
		} else {
			radiosonde.Status = domain.RadiosondeStatusRetired
		}
		_ = s.store.SaveRadiosonde(radiosonde)
	}
	return nil
}

// ListAvailableRadiosondes 查询当前可用设备（校验合格、未过期、未被占用）
func (s *Service) ListAvailableRadiosondes() ([]domain.Radiosonde, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock.Now()
	all := s.store.ListRadiosondes()
	available := make([]domain.Radiosonde, 0)
	requiredSensors := []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure}

	for _, r := range all {
		if r.Status != domain.RadiosondeStatusAvailable {
			continue
		}
		// 检查传感器校验
		valid := true
		for _, sensor := range requiredSensors {
			cal, ok := s.store.GetLatestCalibration(r.ID, sensor)
			if !ok || cal.Result != domain.CalibrationResultPassed || !cal.ValidUntil.After(now) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		// 检查未被占用
		if _, exists := s.store.GetActiveAssemblyByRadiosonde(r.ID); exists {
			continue
		}
		available = append(available, r)
	}

	// 稳定排序：按 ID 升序
	sort.Slice(available, func(i, j int) bool {
		return available[i].ID < available[j].ID
	})

	return available, nil
}
