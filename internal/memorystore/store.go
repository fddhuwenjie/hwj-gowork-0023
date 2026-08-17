package memorystore

import (
	"sync"

	"radiosonde-release-service/internal/domain"
)

// Store 线程安全内存存储实现
type Store struct {
	mu           sync.RWMutex
	radiosondes  map[string]domain.Radiosonde
	calibrations map[string][]domain.Calibration // key: radiosondeID
	tasks        map[string]domain.MissionTask
	assemblies   map[string]domain.AssemblyRecord // key: taskID
	recoveries   map[string]domain.RecoveryResult // key: taskID
}

func NewStore() *Store {
	return &Store{
		radiosondes:  make(map[string]domain.Radiosonde),
		calibrations: make(map[string][]domain.Calibration),
		tasks:        make(map[string]domain.MissionTask),
		assemblies:   make(map[string]domain.AssemblyRecord),
		recoveries:   make(map[string]domain.RecoveryResult),
	}
}

func (s *Store) SaveRadiosonde(r domain.Radiosonde) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.radiosondes[r.ID] = r
	return nil
}

func (s *Store) GetRadiosonde(id string) (domain.Radiosonde, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.radiosondes[id]
	return r, ok
}

func (s *Store) ListRadiosondes() []domain.Radiosonde {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]domain.Radiosonde, 0, len(s.radiosondes))
	for _, r := range s.radiosondes {
		list = append(list, r)
	}
	return list
}

func (s *Store) SaveCalibration(c domain.Calibration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calibrations[c.RadiosondeID] = append(s.calibrations[c.RadiosondeID], c)
	return nil
}

// GetLatestCalibration 返回指定探空仪、指定传感器类型中按业务校验时间
// (CalibratedAt) 最新的一条校验记录。
//
// 校验结论以校验时间为准，与登记（提交）先后无关：乱序补录一条更早的历史
// 校验不会覆盖更新的校验结论。当多条记录的 CalibratedAt 相同时，以
// ValidUntil 更晚者作为当前有效结论，同样不依赖登记顺序。
func (s *Store) GetLatestCalibration(radiosondeID, sensorType string) (domain.Calibration, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cals, ok := s.calibrations[radiosondeID]
	if !ok {
		return domain.Calibration{}, false
	}
	var latest domain.Calibration
	found := false
	for _, c := range cals {
		if c.SensorType != sensorType {
			continue
		}
		if !found || laterCalibration(c, latest) {
			latest = c
			found = true
		}
	}
	return latest, found
}

// laterCalibration 判断 a 是否比 b 是更新的校验结论：先比较 CalibratedAt，
// 相同时再比较 ValidUntil。两者均不依赖登记顺序。
func laterCalibration(a, b domain.Calibration) bool {
	if !a.CalibratedAt.Equal(b.CalibratedAt) {
		return a.CalibratedAt.After(b.CalibratedAt)
	}
	return a.ValidUntil.After(b.ValidUntil)
}

func (s *Store) SaveTask(t domain.MissionTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[t.ID] = t
	return nil
}

func (s *Store) GetTask(id string) (domain.MissionTask, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[id]
	return t, ok
}

func (s *Store) UpdateTask(t domain.MissionTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[t.ID]; !ok {
		return domain.ErrTaskNotFound
	}
	s.tasks[t.ID] = t
	return nil
}

func (s *Store) ListTasks() []domain.MissionTask {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]domain.MissionTask, 0, len(s.tasks))
	for _, t := range s.tasks {
		list = append(list, t)
	}
	return list
}

func (s *Store) SaveAssembly(a domain.AssemblyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.assemblies[a.TaskID] = a
	return nil
}

func (s *Store) GetAssemblyByTask(taskID string) (domain.AssemblyRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.assemblies[taskID]
	return a, ok
}

func (s *Store) GetActiveAssemblyByRadiosonde(radiosondeID string) (domain.AssemblyRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.assemblies {
		if a.RadiosondeID == radiosondeID {
			// 检查对应任务是否未结束
			if task, ok := s.tasks[a.TaskID]; ok {
				if task.Status == domain.TaskStatusAssembled || task.Status == domain.TaskStatusReleased {
					return a, true
				}
			}
		}
	}
	return domain.AssemblyRecord{}, false
}

func (s *Store) DeleteAssembly(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.assemblies[taskID]; !ok {
		return domain.ErrNoAssemblyRecord
	}
	delete(s.assemblies, taskID)
	return nil
}

func (s *Store) SaveRecovery(r domain.RecoveryResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recoveries[r.TaskID] = r
	return nil
}

func (s *Store) GetRecoveryByTask(taskID string) (domain.RecoveryResult, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.recoveries[taskID]
	return r, ok
}
