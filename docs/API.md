# 接口与状态说明

服务使用 JSON 作为请求和响应格式，默认监听 `:8080`。登记探空仪后，需要分别提交温度、湿度和气压传感器的校验记录，三个传感器最近一次校验都合格且失效时刻晚于当前时间时，设备才允许装配。

放球任务依次经过 `created`、`assembled`、`released` 和 `completed`。窗口校验以请求中上报的实际放行时间为准，而非提交时刻：因此放行窗口结束后补录一条实际发生在窗口内的放行记录仍可被接受；只有实际放行时间本身早于 `window_start` 或晚于 `window_end` 时，本次装配才会被撤销，任务回到 `created`，设备恢复可用且装配记录被删除。回收成功后设备恢复可用；回收失败后设备转为 `retired`，不会出现在可用设备查询中。

## 主要接口

- `POST /radiosondes`：登记探空仪。
- `POST /calibrations`：登记传感器校验记录。
- `POST /tasks`：创建放球任务。
- `POST /tasks/{id}/assemble`：为任务装配探空仪。
- `DELETE /tasks/{id}/assembly`：撤销任务装配。
- `POST /tasks/{id}/release`：确认任务放行。
- `POST /tasks/{id}/recover`：登记遥测结束时间和回收结果。
- `GET /radiosondes/available`：按探空仪 ID 稳定返回当前可用设备。
