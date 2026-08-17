package service

import (
	"errors"
	"testing"
	"time"

	"radiosonde-release-service/internal/domain"
	"radiosonde-release-service/internal/memorystore"
)

// fakeClock 可控时钟
type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time { return f.now }

func setupService(t *testing.T) (*Service, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)}
	store := memorystore.NewStore()
	svc := NewService(store, clock)
	return svc, clock
}

func registerRadiosonde(t *testing.T, svc *Service, id string) {
	t.Helper()
	err := svc.RegisterRadiosonde(domain.Radiosonde{
		ID:           id,
		Model:        "TestModel",
		SerialNumber: "SN-" + id,
	})
	if err != nil {
		t.Fatalf("注册探空仪失败: %v", err)
	}
}

func registerCalibration(t *testing.T, svc *Service, radiosondeID, sensorType string, validUntil time.Time, result string) {
	t.Helper()
	err := svc.RegisterCalibration(domain.Calibration{
		RadiosondeID: radiosondeID,
		SensorType:   sensorType,
		CalibratedAt: validUntil.Add(-24 * time.Hour),
		ValidUntil:   validUntil,
		Result:       result,
	})
	if err != nil {
		t.Fatalf("登记校验失败: %v", err)
	}
}

func createTask(t *testing.T, svc *Service, id string, start, end time.Time) {
	t.Helper()
	err := svc.CreateMissionTask(domain.MissionTask{
		ID:          id,
		WindowStart: start,
		WindowEnd:   end,
	})
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
}

func TestNormalBusinessFlow(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()

	// 1. 登记探空仪
	registerRadiosonde(t, svc, "RS-001")

	// 2. 登记三个传感器校验，均合格且未过期（有效期到明天）
	validUntil := now.Add(24 * time.Hour)
	registerCalibration(t, svc, "RS-001", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	// 3. 创建放球任务，窗口包含当前时间
	taskID := "T-001"
	createTask(t, svc, taskID, now.Add(-1*time.Hour), now.Add(2*time.Hour))

	// 4. 装配设备
	if err := svc.AssembleRadiosonde(taskID, "RS-001"); err != nil {
		t.Fatalf("装配失败: %v", err)
	}

	// 验证任务状态为 assembled，设备状态为 occupied
	task, _ := svc.store.GetTask(taskID)
	if task.Status != domain.TaskStatusAssembled {
		t.Fatalf("期望任务状态 assembled，实际 %s", task.Status)
	}
	rs, _ := svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusOccupied {
		t.Fatalf("期望设备状态 occupied，实际 %s", rs.Status)
	}

	// 5. 放行确认，时间在窗口内
	releaseTime := now.Add(30 * time.Minute)
	if err := svc.ReleaseTask(taskID, releaseTime); err != nil {
		t.Fatalf("放行失败: %v", err)
	}
	task, _ = svc.store.GetTask(taskID)
	if task.Status != domain.TaskStatusReleased || task.ActualReleaseTime == nil || !task.ActualReleaseTime.Equal(releaseTime) {
		t.Fatalf("放行后状态或时间不正确: %+v", task)
	}

	// 6. 记录回收
	recoveryTime := now.Add(3 * time.Hour)
	telEnd := now.Add(2 * time.Hour)
	if err := svc.RecoverTask(taskID, domain.RecoveryResult{
		RecoveryTime:     recoveryTime,
		TelemetryEndTime: telEnd,
		Success:          true,
	}); err != nil {
		t.Fatalf("回收失败: %v", err)
	}
	task, _ = svc.store.GetTask(taskID)
	if task.Status != domain.TaskStatusCompleted {
		t.Fatalf("期望任务状态 completed，实际 %s", task.Status)
	}
	rs, _ = svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusAvailable {
		t.Fatalf("期望设备状态 available，实际 %s", rs.Status)
	}
}

func TestAssembleFailsWhenCalibrationInvalid(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")

	// 温度校验不合格
	registerCalibration(t, svc, "RS-001", domain.SensorTemperature, now.Add(24*time.Hour), domain.CalibrationResultFailed)
	registerCalibration(t, svc, "RS-001", domain.SensorHumidity, now.Add(24*time.Hour), domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorPressure, now.Add(24*time.Hour), domain.CalibrationResultPassed)

	createTask(t, svc, "T-001", now.Add(-1*time.Hour), now.Add(2*time.Hour))

	err := svc.AssembleRadiosonde("T-001", "RS-001")
	if !errors.Is(err, domain.ErrSensorCalibrationFailed) {
		t.Fatalf("期望错误 ErrSensorCalibrationFailed，实际 %v", err)
	}

	// 状态应不变：任务仍 created，设备仍 available
	task, _ := svc.store.GetTask("T-001")
	if task.Status != domain.TaskStatusCreated {
		t.Fatalf("任务状态应保持 created，实际 %s", task.Status)
	}
	rs, _ := svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusAvailable {
		t.Fatalf("设备状态应保持 available，实际 %s", rs.Status)
	}
}

func TestReleaseOutsideWindowRollsBackOccupancy(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")
	validUntil := now.Add(24 * time.Hour)
	registerCalibration(t, svc, "RS-001", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	taskID := "T-001"
	createTask(t, svc, taskID, now.Add(1*time.Hour), now.Add(2*time.Hour))

	if err := svc.AssembleRadiosonde(taskID, "RS-001"); err != nil {
		t.Fatalf("装配失败: %v", err)
	}

	// 放行时间在窗口外（早于开始）
	releaseTime := now // now = 10:00, 窗口开始 11:00
	err := svc.ReleaseTask(taskID, releaseTime)
	if !errors.Is(err, domain.ErrReleaseTimeOutsideWindow) {
		t.Fatalf("期望错误 ErrReleaseTimeOutsideWindow，实际 %v", err)
	}

	// 放行失败完整撤销装配：任务回到 created，设备恢复 available。
	task, _ := svc.store.GetTask(taskID)
	if task.Status != domain.TaskStatusCreated {
		t.Fatalf("任务状态应回到 created，实际 %s", task.Status)
	}
	rs, _ := svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusAvailable {
		t.Fatalf("设备状态应恢复 available，实际 %s", rs.Status)
	}
	if _, ok := svc.store.GetAssemblyByTask(taskID); ok {
		t.Fatal("失败放行的装配记录应被删除")
	}

	// 设备释放后可以装配到其他任务。
	createTask(t, svc, "T-002", now.Add(-1*time.Hour), now.Add(2*time.Hour))
	err = svc.AssembleRadiosonde("T-002", "RS-001")
	if err != nil {
		t.Fatalf("放行失败回滚后应可重新装配，实际 %v", err)
	}
}

func TestCalibrationExpiringNowIsUnavailable(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")
	for _, sensor := range []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure} {
		registerCalibration(t, svc, "RS-001", sensor, now, domain.CalibrationResultPassed)
	}
	createTask(t, svc, "T-001", now.Add(-time.Hour), now.Add(time.Hour))

	if err := svc.AssembleRadiosonde("T-001", "RS-001"); !errors.Is(err, domain.ErrSensorCalibrationFailed) {
		t.Fatalf("到期时刻的校验应视为已过期，实际 %v", err)
	}
	available, err := svc.ListAvailableRadiosondes()
	if err != nil || len(available) != 0 {
		t.Fatalf("已到期设备不应出现在可用列表，列表=%+v 错误=%v", available, err)
	}
}

func TestFailedRecoveryRetiresDevice(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")
	validUntil := now.Add(24 * time.Hour)
	for _, sensor := range []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure} {
		registerCalibration(t, svc, "RS-001", sensor, validUntil, domain.CalibrationResultPassed)
	}
	createTask(t, svc, "T-001", now.Add(-time.Hour), now.Add(time.Hour))
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); err != nil {
		t.Fatalf("装配失败: %v", err)
	}
	if err := svc.ReleaseTask("T-001", now); err != nil {
		t.Fatalf("放行失败: %v", err)
	}
	if err := svc.RecoverTask("T-001", domain.RecoveryResult{
		RecoveryTime:     now.Add(2 * time.Hour),
		TelemetryEndTime: now.Add(time.Hour),
		Success:          false,
	}); err != nil {
		t.Fatalf("登记回收失败结果失败: %v", err)
	}

	rs, _ := svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusRetired {
		t.Fatalf("回收失败设备应退役，实际 %s", rs.Status)
	}
	available, err := svc.ListAvailableRadiosondes()
	if err != nil || len(available) != 0 {
		t.Fatalf("回收失败设备不应重新可用，列表=%+v 错误=%v", available, err)
	}
}

func TestOutOfOrderCalibrationUsesLatestTimestamp(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")

	for _, sensor := range []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure} {
		if err := svc.RegisterCalibration(domain.Calibration{
			RadiosondeID: "RS-001",
			SensorType:   sensor,
			CalibratedAt: now.Add(-time.Hour),
			ValidUntil:   now.Add(24 * time.Hour),
			Result:       domain.CalibrationResultPassed,
		}); err != nil {
			t.Fatalf("登记最新校验失败: %v", err)
		}
	}
	if err := svc.RegisterCalibration(domain.Calibration{
		RadiosondeID: "RS-001",
		SensorType:   domain.SensorTemperature,
		CalibratedAt: now.Add(-2 * time.Hour),
		ValidUntil:   now.Add(20 * time.Hour),
		Result:       domain.CalibrationResultFailed,
	}); err != nil {
		t.Fatalf("补录历史校验失败: %v", err)
	}
	createTask(t, svc, "T-001", now.Add(-time.Hour), now.Add(time.Hour))

	available, err := svc.ListAvailableRadiosondes()
	if err != nil || len(available) != 1 || available[0].ID != "RS-001" {
		t.Fatalf("补录旧记录后设备仍应可用，列表=%+v 错误=%v", available, err)
	}
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); err != nil {
		t.Fatalf("装配应以业务时间最新的合格校验为准，实际 %v", err)
	}
}

// TestBackfilledEarlierPassedButExpiredKeepsDeviceAvailable 复现线上症状：
// 设备本处于校验有效期内，事后补录一条更早、本身已过期的合格校验。结论应仍以
// 业务时间最新（仍在有效期内）的那条为准，设备不应从可用列表消失，装配不受影响。
func TestBackfilledEarlierPassedButExpiredKeepsDeviceAvailable(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")

	// 当前生效的校验：业务时间较新，仍在有效期内。
	for _, sensor := range []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure} {
		if err := svc.RegisterCalibration(domain.Calibration{
			RadiosondeID: "RS-001",
			SensorType:   sensor,
			CalibratedAt: now.Add(-time.Hour),
			ValidUntil:   now.Add(24 * time.Hour),
			Result:       domain.CalibrationResultPassed,
		}); err != nil {
			t.Fatalf("登记最新校验失败: %v", err)
		}
	}
	// 乱序补录一条更早的温度校验：合格，但 valid_until 已早于当前时间。
	if err := svc.RegisterCalibration(domain.Calibration{
		RadiosondeID: "RS-001",
		SensorType:   domain.SensorTemperature,
		CalibratedAt: now.Add(-48 * time.Hour),
		ValidUntil:   now.Add(-24 * time.Hour),
		Result:       domain.CalibrationResultPassed,
	}); err != nil {
		t.Fatalf("补录历史校验失败: %v", err)
	}

	createTask(t, svc, "T-001", now.Add(-time.Hour), now.Add(time.Hour))

	// 设备仍应可用：补录的过期记录不参与结论。
	available, err := svc.ListAvailableRadiosondes()
	if err != nil || len(available) != 1 || available[0].ID != "RS-001" {
		t.Fatalf("补录过期旧记录后设备仍应可用，列表=%+v 错误=%v", available, err)
	}
	// 装配不应被乱序补录阻断。
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); err != nil {
		t.Fatalf("装配应以最新合格校验为准，实际 %v", err)
	}
}

// TestBackfilledNewerFailedOverridesPassed 确认反向也成立：补录一条业务时间
// 更新的不合格校验时，结论应切换为不合格，设备不再可用。即“最新”始终按
// CalibratedAt 判定，与登记顺序无关。
func TestBackfilledNewerFailedOverridesPassed(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")

	for _, sensor := range []string{domain.SensorTemperature, domain.SensorHumidity, domain.SensorPressure} {
		if err := svc.RegisterCalibration(domain.Calibration{
			RadiosondeID: "RS-001",
			SensorType:   sensor,
			CalibratedAt: now.Add(-48 * time.Hour),
			ValidUntil:   now.Add(24 * time.Hour),
			Result:       domain.CalibrationResultPassed,
		}); err != nil {
			t.Fatalf("登记历史校验失败: %v", err)
		}
	}
	// 补录一条业务时间更新的不合格温度校验：结论应随之切换为不合格。
	if err := svc.RegisterCalibration(domain.Calibration{
		RadiosondeID: "RS-001",
		SensorType:   domain.SensorTemperature,
		CalibratedAt: now.Add(-time.Hour),
		ValidUntil:   now.Add(24 * time.Hour),
		Result:       domain.CalibrationResultFailed,
	}); err != nil {
		t.Fatalf("补录最新不合格校验失败: %v", err)
	}

	createTask(t, svc, "T-001", now.Add(-time.Hour), now.Add(time.Hour))

	available, err := svc.ListAvailableRadiosondes()
	if err != nil || len(available) != 0 {
		t.Fatalf("补录最新不合格校验后设备不应可用，列表=%+v 错误=%v", available, err)
	}
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); !errors.Is(err, domain.ErrSensorCalibrationFailed) {
		t.Fatalf("期望 ErrSensorCalibrationFailed，实际 %v", err)
	}
}

func TestRadiosondeOccupiedByTwoUnfinishedTasks(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")
	validUntil := now.Add(24 * time.Hour)
	registerCalibration(t, svc, "RS-001", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	createTask(t, svc, "T-001", now.Add(-1*time.Hour), now.Add(2*time.Hour))
	createTask(t, svc, "T-002", now.Add(-1*time.Hour), now.Add(2*time.Hour))

	// 任务1装配成功
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); err != nil {
		t.Fatalf("任务1装配失败: %v", err)
	}

	// 任务2装配同一设备应失败
	err := svc.AssembleRadiosonde("T-002", "RS-001")
	if !errors.Is(err, domain.ErrRadiosondeOccupied) {
		t.Fatalf("期望错误 ErrRadiosondeOccupied，实际 %v", err)
	}

	// 撤销任务1装配后，任务2可以装配
	if err := svc.CancelAssembly("T-001"); err != nil {
		t.Fatalf("撤销装配失败: %v", err)
	}
	if err := svc.AssembleRadiosonde("T-002", "RS-001"); err != nil {
		t.Fatalf("撤销后任务2装配应成功，实际 %v", err)
	}
}

func TestAvailableRadiosondesQuery(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()

	// RS-A：完全符合条件
	registerRadiosonde(t, svc, "RS-A")
	validUntil := now.Add(24 * time.Hour)
	registerCalibration(t, svc, "RS-A", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-A", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-A", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	// RS-B：传感器校验过期
	registerRadiosonde(t, svc, "RS-B")
	expired := now.Add(-1 * time.Hour)
	registerCalibration(t, svc, "RS-B", domain.SensorTemperature, expired, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-B", domain.SensorHumidity, expired, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-B", domain.SensorPressure, expired, domain.CalibrationResultPassed)

	// RS-C：传感器校验合格但结果不合格（一个失败）
	registerRadiosonde(t, svc, "RS-C")
	registerCalibration(t, svc, "RS-C", domain.SensorTemperature, validUntil, domain.CalibrationResultFailed)
	registerCalibration(t, svc, "RS-C", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-C", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	// RS-D：校验合格但被占用（已装配未结束）
	registerRadiosonde(t, svc, "RS-D")
	registerCalibration(t, svc, "RS-D", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-D", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-D", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)
	createTask(t, svc, "T-OCC", now.Add(-1*time.Hour), now.Add(2*time.Hour))
	if err := svc.AssembleRadiosonde("T-OCC", "RS-D"); err != nil {
		t.Fatalf("RS-D 装配失败: %v", err)
	}

	// 查询可用设备，应该只有 RS-A
	available, err := svc.ListAvailableRadiosondes()
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(available) != 1 || available[0].ID != "RS-A" {
		t.Fatalf("期望只有 RS-A 可用，实际 %+v", available)
	}

	// 验证排序：添加 RS-E 可用，应该按ID排序
	registerRadiosonde(t, svc, "RS-E")
	registerCalibration(t, svc, "RS-E", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-E", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-E", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	available, _ = svc.ListAvailableRadiosondes()
	if len(available) != 2 {
		t.Fatalf("期望2个可用，实际 %d", len(available))
	}
	if available[0].ID != "RS-A" || available[1].ID != "RS-E" {
		t.Fatalf("排序错误: %+v", available)
	}
}

func TestCancelAssemblyRollsBack(t *testing.T) {
	svc, clock := setupService(t)
	now := clock.Now()
	registerRadiosonde(t, svc, "RS-001")
	validUntil := now.Add(24 * time.Hour)
	registerCalibration(t, svc, "RS-001", domain.SensorTemperature, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorHumidity, validUntil, domain.CalibrationResultPassed)
	registerCalibration(t, svc, "RS-001", domain.SensorPressure, validUntil, domain.CalibrationResultPassed)

	createTask(t, svc, "T-001", now.Add(-1*time.Hour), now.Add(2*time.Hour))
	if err := svc.AssembleRadiosonde("T-001", "RS-001"); err != nil {
		t.Fatalf("装配失败: %v", err)
	}

	// 撤销装配
	if err := svc.CancelAssembly("T-001"); err != nil {
		t.Fatalf("撤销装配失败: %v", err)
	}

	// 任务状态回 created，设备状态回 available，装配记录删除
	task, _ := svc.store.GetTask("T-001")
	if task.Status != domain.TaskStatusCreated {
		t.Fatalf("任务状态应回 created，实际 %s", task.Status)
	}
	rs, _ := svc.store.GetRadiosonde("RS-001")
	if rs.Status != domain.RadiosondeStatusAvailable {
		t.Fatalf("设备状态应回 available，实际 %s", rs.Status)
	}
	if _, ok := svc.store.GetAssemblyByTask("T-001"); ok {
		t.Fatal("装配记录应被删除")
	}
	// 可以再次装配同一设备到新任务
	createTask(t, svc, "T-002", now.Add(-1*time.Hour), now.Add(2*time.Hour))
	if err := svc.AssembleRadiosonde("T-002", "RS-001"); err != nil {
		t.Fatalf("重新装配应成功，实际 %v", err)
	}
}
