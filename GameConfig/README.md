# GameConfig — 客户端/服务器共享配置交付目录

客户端与服务器的移动手感参数、状态迁移表、位移曲线、体素数据统一从本目录读取。
本目录里既有“录入源”，也有“生成产物”：

- **状态配置**统一录入 `StateConfig/state_config.xlsx`。导出中心的“状态配置”同时生成动画参数、三层事件策略和服务端阶段表。
- **曲线数据**：`Curves/` 下每条曲线一个 `.bytes` 文件（关键点数组），由导表管线从客户端动画剪辑烘焙，双端按 state_config 里的路径读取。
- **玩家移动参数**：录入源是 `Player/player_config.xlsx`（服务器 6 个数值字段 + 客户端数值 + 相机回正，共 32 个），生成 `Player/player_config.bytes`（服务器读）与客户端 `Resources/Config/PlayerConfig.bytes`。
- **体素数据**：由 Unity 工具生成。

不要手改任何 `.bytes` 生成物与两端协议生成代码，它们由 Excel + 管线产出。

## 目录结构

| 文件 | 内容 |
|---|---|
| `StateConfig/state_config.xlsx` | 三层状态的 Excel 录入源 |
| `StateTransitionTable/state_transition_table.bytes` | 三层事件策略与每层的事件目标，客户端和服务端各一份 |
| `StateTransitionTable/phase_table.bytes` | 服务端的全局阶段权限与合法跳转 |
| `StateConfig/state_config.bytes` | 状态配置表 server 字段（FlatBuffers，含曲线路径 + 时长 + max_per_frame，Go 读取） |
| `Curves/` | 位移曲线 FlatBuffers 二进制（每条曲线一个 .bytes，双端按 state_config 路径读取；客户端副本在 `Assets/Resources/Curves/`） |
| `Player/player_config.xlsx` | 玩家配置 Excel 录入源（仅服务器实际读取的 6 个数值字段） |
| `Player/player_config.bytes` | 数值玩家配置（由 Excel 导表生成，服务器读） |
| `MainCity_voxels.bytes` | 体素地形数据（Unity `Tools > Voxel Generator` 生成，服务器读取） |
| `README.md` | 本文档 |

## 通用导表管线（表头驱动）

三张表统一为 3 行表头格式：第 1 行=字段名、第 2 行=数据类型（`float/int/string/bool/string_array/recentering`）、第 3 行=端（`server/client/both`）。导出时按端把字段分流到服务器与客户端两份 FlatBuffers 二进制（`.bytes`，零拷贝读取）；`recentering` 是自定义复合类型（紧凑数组 `0,25,0.5,4;...`）。公共管线（`Assets/Config/Editor/`）：`ConfigTableParser`（按类型逐列解析）+ `ConfigTableExporter`（反射填充 → FlatBufferBuilder 打包）+ `ConfigTableDefinitions`（三张表的声明式定义与校验钩子）。新增配置表 = 在 Definitions 加一份定义 + 执行一次“生成配置协议代码”。

入口：Unity 菜单 `BigWorld/Config/配置导出中心`（打开Excel / 导出指定表 / 一键导出全部；状态配置卡片可勾选“生成位移曲线”）。

**协议代码生成**：配置二进制为 FlatBuffers 格式（`Common/proto/config.fbs`，由配置表头自动生成）。改了表头（加列/改类型/调列序）后执行 Unity 菜单 `BigWorld/Config/生成配置协议代码`：重新生成 config.fbs 并调用 `.tools/flatc/flatc.exe` 产出两端访问代码（C# `Assets/Scripts/Network/Generated/` + Go `Common/pb/`），随后重新导出全部表。列序即字段布局，调列序必须重新生成协议并重导。

## 状态配置表读写流程（Excel 源）

```
编辑 GameConfig/StateConfig/state_config.xlsx   (唯一录入源)
        │
        └─ Unity 菜单 BigWorld/Config/配置导出中心 → 导出"状态配置"
           ├─ [勾选"生成位移曲线"] Source/*.anim → InPlace/*.anim（根位移压平）→ Curves/*.bytes → 路径回写 xlsx
           ├─ 生成 GameConfig/StateTransitionTable/state_transition_table.bytes 和 Assets/Resources/Config/StateTransitionTable.bytes
           ├─ 生成 GameConfig/StateTransitionTable/phase_table.bytes
           ├─ 生成 GameConfig/StateConfig/state_config.bytes（server 字段，Go 读）
           └─ 生成 Assets/Resources/Config/StateConfig.bytes（client 字段，运行时读）
```

源动画只读：`Assets/Animations/Player/Source` 是唯一动画源，导出过程不修改它。导出把源复制成
`Assets/Animations/Player/InPlace` 下的原地版本（`mixamorig:Hips` 的 `m_LocalPosition` 压平为首帧值，其余曲线原样），
位移曲线仍从源文件采样。首次导出用 `AssetDatabase.CopyAsset` 建副本并保留其 GUID，之后每次只重写副本内容，
因此重复导出结果一致（幂等），状态机引用不会失效。

`LowerBody` 每行配置一个移动状态，字段包括 `state`（两端）、`animation_name`（客户端，`Assets/Animations/Player/Source`
下的 AnimationClip 名）、`curve_x/y/z`（两端，曲线相对路径如 `Curves/Walk/Walk_x`，无曲线的状态留空）、
`duration_seconds`（两端，动画时长）、`total_ticks`/`loop`（客户端）、`max_per_frame`（服务器，无曲线状态的每帧位移上限）。
运行时客户端由 `StateConfigTable` 按路径零拷贝读取曲线 `.bytes`（`SimCurve` 直接包裹 FlatBuffers 访问器，无关键点拷贝）；
Go 服务器读 server `.bytes` 并按路径加载 `GameConfig/Curves` 下的曲线文件组装位移表。

## player_config 读写流程（Excel 源）

```
编辑 GameConfig/Player/player_config.xlsx   (唯一录入源，32 个字段)
        │
        └─ Unity 菜单 BigWorld/Config/配置导出中心 → 导出"玩家配置"
           ├─ 生成 GameConfig/Player/player_config.bytes（服务器读）
           └─ 生成 Assets/Resources/Config/PlayerConfig.bytes（客户端运行时读）
```

- `player_config.bytes` 为扁平一层结构：8 个标量键（`sprint_to_run_time`、`fall_speed_limit`、`gravity`、`collider_height`、`collider_center_y`、`collider_radius`、`step_height_percentage`、`voxel_max_step_height`）+ 2 个数组键（`camera_backwards`、`camera_sideways`，各 3 条角度区间）。Excel 共 10 行：标量各一行，相机回正各一行，值用紧凑数组形式（3 组“最小角,最大角,等待,时长”，分号分隔，如 `0,25,0.5,4;25,60,0.3,2.5;60,90,0,1.5`），不能增删。
- 客户端不再使用 `Player.asset`：运行时由 `PlayerConfigTable.Load()` 从 `Resources/Config/PlayerConfig.bytes` 读取，与 `StateConfigTable`/`MoveTransitionTable` 的加载方式一致。


**体素数据**：`Tools > Voxel Generator` 生成时默认输出到本目录（`GameConfig/MainCity_voxels.bytes`），
并自动同步一份到客户端 `Assets/Resources/VoxelData/`（运行时 `Resources.Load` 加载，且只有客户端
工程内文件才打包，故两份是同步副本，本目录为源）。

## player_config 字段 ↔ 客户端类映射

客户端从导出的玩家配置中读取以下字段。

- `sprint_to_run_time` → `SprintToRunTime`（冲刺自动转跑步时间）
- `fall_speed_limit` / `gravity` → `FallSpeedLimit` / `Gravity`（gravity 是服务器重力参数）
- `collider_height` / `collider_center_y` / `collider_radius` → `ColliderHeight` / `ColliderCenterY` / `ColliderRadius`（服务器用它算落点/碰撞）
- `step_height_percentage` → `StepHeightPercentage`
- `voxel_max_step_height` → `VoxelMaxStepHeight`
- `camera_backwards` 和 `camera_sideways` 仍随表导出，客户端已移除自动回正逻辑，不再读取这两个字段。
- 动画名与位移曲线路径不在本文件，见 `StateConfig/state_config.xlsx`。

## Player/player_config.xlsx 说明

- 工作表名：`server_params`；表头固定为 `A1=字段路径`、`B1=值`、`C1=说明`。
- 只允许出现白名单内的字段（6 个服务器数值字段 + 24 个相机回正字段），缺少、重复、未知字段都会导表失败；值必须是数字，并做基本范围校验（重力/下落限速/碰撞体高度必须 > 0，相机角度 0-360 且下限 ≤ 上限等）。
- 不要在该 sheet 的 A/B/C 三列之外填写内容。

## 服务器如何派生移动参数

服务器读取后按以下公式派生（见 `world/gameconfig.go`）：

| 服务器字段 | 共享配置来源 |
|---|---|
| `max_step_height` | `voxel_max_step_height` |
| `sprint_to_run_time` | `sprint_to_run_time` |
| `fall_gravity_mps2` | `gravity` |
| `fall_speed_limit_mps` | `fall_speed_limit` |
| `player_height` / `player_center_y` | `collider_height` / `collider_center_y` |

> 服务器不再有移动参数副本：`fall_gravity_mps2` 等值全部从 `Player/player_config.bytes` 派生，
> 服务端从 `Common/Config.json` 读取 `player_config_file`、`state_config_file`、`state_transition_table_file` 和 `phase_table_file` 路径。
> 上表中这些数值字段的录入源是 `Player/player_config.xlsx`；改完后执行
> `BigWorld/Config/配置导出中心` 导出玩家配置，服务器重启即生效。

## 三层事件策略

`Global` 保存阶段权限和合法跳转，`LowerBody` 保存移动状态和曲线，`UpperBody` 保存上半身状态。三页的事件列相同，每个事件格填一个数字。

| 策略 | 当前层的处理 |
|---|---|
| 0 KEEP | 接受事件并保持本层状态 |
| 1 BLOCK | 拒绝整个事件，所有层和方向都保持原状 |
| 2 INTERRUPT | 所有层允许时，切换到本层配置的目标状态 |

在目标行的 `target_events` 填写事件名，多个事件用英文逗号分隔。一个事件在每层最多指向一行。全局阶段由服务端通过 `applyPhase` 切换，普通动作只能查询全局策略。
例如跑步时收到 `Equip`，下半身继续跑步，上半身进入装备状态。装备过程中收到 `Dash` 会拒绝整个事件。下落时若允许翻滚，`Roll` 会让下半身开始翻滚，同时将装备中的上半身切回 `Empty`。

在 `LowerBody` 的 `state_enum` 填写协议枚举名。导出时 `MoveStateMappingGenerator` 刷新双端映射。事件列发生变化时，同步双端事件注册和取值代码，执行“生成配置协议代码”，再重新导出全部表。服务器启动时校验全局、上下半身行和事件目标。
上半身动作完成由 `EquipDone` 和 `UnequipDone` 表示。现有移动协议仍传动作请求与方向，服务端继续使用 `AckTick` 确认输入，装备事件尚未接入网络。

## 注意

- 重力：共享值取客户端 `airborne.fall.gravity = 10`，与旧服务器 config.json 的 `1.0` 不同，统一后服务器自由落体会更快，需实测手感。
