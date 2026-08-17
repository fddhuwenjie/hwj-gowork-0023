package domain

import "errors"

var (
	ErrRadiosondeNotFound      = errors.New("探空仪不存在")
	ErrTaskNotFound            = errors.New("任务不存在")
	ErrInvalidTaskState        = errors.New("任务状态不允许此操作")
	ErrSensorCalibrationFailed = errors.New("传感器校验不合格或已过期")
	ErrRadiosondeOccupied      = errors.New("设备已被其他未结束任务占用")
	ErrReleaseTimeOutsideWindow = errors.New("放行时间不在任务窗口内")
	ErrNoAssemblyRecord        = errors.New("不存在装配记录")
	ErrRecoveryAlreadyExists   = errors.New("该任务已有回收记录")
	ErrInvalidRadiosondeID     = errors.New("无效的探空仪ID")
	ErrInvalidTaskID           = errors.New("无效的任务ID")
)
