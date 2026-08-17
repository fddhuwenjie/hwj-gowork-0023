package memorystore

import (
	"testing"
	"time"

	"radiosonde-release-service/internal/domain"
)

func mustSave(t *testing.T, s *Store, c domain.Calibration) {
	t.Helper()
	if err := s.SaveCalibration(c); err != nil {
		t.Fatalf("SaveCalibration 失败: %v", err)
	}
}

// TestGetLatestCalibrationPicksMaxCalibratedAt 确认“最新”按业务校验时间
// (CalibratedAt) 判定，而非登记顺序：乱序补录更早的历史记录不会成为结论，
// 乱序补录更新的记录会取代旧结论。
func TestGetLatestCalibrationPicksMaxCalibratedAt(t *testing.T) {
	s := NewStore()
	const rs = "RS-001"
	const sensor = domain.SensorTemperature

	// 先登记一条较新的合格校验。
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   sensor,
		CalibratedAt: time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2025, 2, 10, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultPassed,
	})
	// 乱序补录一条更早的不合格校验（后提交）。
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   sensor,
		CalibratedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultFailed,
	})

	got, ok := s.GetLatestCalibration(rs, sensor)
	if !ok {
		t.Fatal("期望找到校验记录")
	}
	want := time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC)
	if !got.CalibratedAt.Equal(want) {
		t.Fatalf("应以 CalibratedAt 最新者为准，期望 %v，实际 %v", want, got.CalibratedAt)
	}
	if got.Result != domain.CalibrationResultPassed {
		t.Fatalf("应取较新合格记录，实际 result=%s", got.Result)
	}

	// 再补录一条更新的不合格校验，结论应切换为该最新记录。
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   sensor,
		CalibratedAt: time.Date(2025, 1, 20, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2025, 2, 20, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultFailed,
	})
	got, ok = s.GetLatestCalibration(rs, sensor)
	if !ok {
		t.Fatal("期望找到校验记录")
	}
	want = time.Date(2025, 1, 20, 0, 0, 0, 0, time.UTC)
	if !got.CalibratedAt.Equal(want) {
		t.Fatalf("补录更新记录后应切换为最新，期望 %v，实际 %v", want, got.CalibratedAt)
	}
	if got.Result != domain.CalibrationResultFailed {
		t.Fatalf("应取最新不合格记录，实际 result=%s", got.Result)
	}
}

// TestGetLatestCalibrationPerSensorType 确认“最新”是按传感器类型分别判定的，
// 不同传感器的记录互不影响。
func TestGetLatestCalibrationPerSensorType(t *testing.T) {
	s := NewStore()
	const rs = "RS-001"

	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   domain.SensorTemperature,
		CalibratedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultPassed,
	})
	// 温度补录一条更早的记录，不应影响湿度传感器的“最新”结论。
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   domain.SensorTemperature,
		CalibratedAt: time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2024, 12, 2, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultFailed,
	})
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs,
		SensorType:   domain.SensorHumidity,
		CalibratedAt: time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC),
		ValidUntil:   time.Date(2025, 2, 5, 0, 0, 0, 0, time.UTC),
		Result:       domain.CalibrationResultPassed,
	})

	temp, ok := s.GetLatestCalibration(rs, domain.SensorTemperature)
	if !ok || !temp.CalibratedAt.Equal(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("温度最新记录应为 2025-01-01，实际 %+v ok=%v", temp, ok)
	}
	hum, ok := s.GetLatestCalibration(rs, domain.SensorHumidity)
	if !ok || !hum.CalibratedAt.Equal(time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("湿度最新记录应为 2025-01-05，实际 %+v ok=%v", hum, ok)
	}
	if _, ok := s.GetLatestCalibration(rs, domain.SensorPressure); ok {
		t.Fatal("未登记气压校验，应返回未找到")
	}
	if _, ok := s.GetLatestCalibration("nope", domain.SensorTemperature); ok {
		t.Fatal("不存在的探空仪应返回未找到")
	}
}

// TestGetLatestCalibrationSameTimestampBreaksTieByValidUntil 确认当多条记录的
// CalibratedAt 相同时，以 ValidUntil 更晚者为结论，且该判定不依赖登记顺序。
func TestGetLatestCalibrationSameTimestampBreaksTieByValidUntil(t *testing.T) {
	const rs = "RS-001"
	const sensor = domain.SensorTemperature
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	// 同一校验时刻，先登记有效期较短的，后登记有效期较长的（乱序）。
	s := NewStore()
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs, SensorType: sensor, CalibratedAt: at,
		ValidUntil: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), Result: domain.CalibrationResultPassed,
	})
	mustSave(t, s, domain.Calibration{
		RadiosondeID: rs, SensorType: sensor, CalibratedAt: at,
		ValidUntil: time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), Result: domain.CalibrationResultPassed,
	})
	got, ok := s.GetLatestCalibration(rs, sensor)
	if !ok {
		t.Fatal("期望找到校验记录")
	}
	if want := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC); !got.ValidUntil.Equal(want) {
		t.Fatalf("同一校验时刻应取 ValidUntil 更晚者，期望 %v 实际 %v", want, got.ValidUntil)
	}

	// 反向登记顺序应得到同样结论，证明不依赖登记顺序。
	s2 := NewStore()
	mustSave(t, s2, domain.Calibration{
		RadiosondeID: rs, SensorType: sensor, CalibratedAt: at,
		ValidUntil: time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), Result: domain.CalibrationResultPassed,
	})
	mustSave(t, s2, domain.Calibration{
		RadiosondeID: rs, SensorType: sensor, CalibratedAt: at,
		ValidUntil: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), Result: domain.CalibrationResultPassed,
	})
	got2, ok := s2.GetLatestCalibration(rs, sensor)
	if !ok {
		t.Fatal("期望找到校验记录")
	}
	if want := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC); !got2.ValidUntil.Equal(want) {
		t.Fatalf("反向登记顺序应得到相同结论，期望 %v 实际 %v", want, got2.ValidUntil)
	}
}
