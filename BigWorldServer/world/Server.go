package main

import (
	"bigworld/world/Config"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"bigworld/common"
	pb "bigworld/common/pb"

	"google.golang.org/protobuf/proto"
)

const (
	loadPlayerTimeout = 8 * time.Second
	autosaveInterval  = 30 * time.Second
)

type WorldServer struct {
	*common.ServerBase
	players           map[uint64]*Character
	playersByAccount  map[string]*Character
	sceneMgr          *SceneMgr
	sceneTriggers     []common.SceneTriggerConfig
	zoneTriggers      []ZoneTrigger
	playerCounter     uint64
	serverCfg         common.ServerConfig
	serverNumID       int
	peerMgr           *WorldPeerMgr
	gatewayConns      map[string]*common.ConnWrapper
	outboundTransfers map[string]*OutboundTransfer
	incomingTransfers map[string]*IncomingTransfer
	transferReqSeq    uint64

	moveTickMs    int64
	rollbackTicks int64
	movePolicy    MovePolicyTable

	dbConn       *common.ConnWrapper
	dbID         string
	dbAddr       string
	dbConnecting bool
	dbMu         sync.Mutex

	dbLoadPendings map[string]*DBLoadPending

	shutdownFlushing bool
	shutdownReqID    uint64
	shutdownDeadline time.Time

	lastAutosave time.Time
}

type DBLoadPending struct {
	conn      *common.ConnWrapper
	account   string
	gatewayID string
	sessionID string
	deadline  time.Time
}

func FillMoveRspState(rsp *common.MoveRsp, s EntitySnapshot) {
	rsp.SimTick = s.Tick
	rsp.X = s.X
	rsp.Y = s.Y
	rsp.Z = s.Z
	rsp.State = s.State
	rsp.VoxelK = int32(s.VoxelK)
	rsp.Airborne = s.Airborne
	rsp.DirX = s.MoveDirX
	rsp.DirZ = s.MoveDirZ
	rsp.CurveNorm = s.CurveNorm
	rsp.StateStartMs = s.StateStartMs
	rsp.FallVelY = s.FallVelY
}

func NewWorldServer(id string, cfg common.ServerConfig) *WorldServer {
	sceneMgr := NewSceneMgr(id, cfg)
	if len(cfg.SceneTriggers) == 0 {
		log.Fatalf("[world %s] scene_triggers is not configured", id)
	}
	if cfg.MovementTickMs <= 0 {
		log.Fatalf("[world %s] movement_tick_ms must be > 0, got %d", id, cfg.MovementTickMs)
	}
	ss := &WorldServer{
		ServerBase:       common.NewServerBase(common.ServerWorld, id),
		players:          make(map[uint64]*Character),
		playersByAccount: make(map[string]*Character),
		sceneMgr:         sceneMgr,
		sceneTriggers:    cfg.SceneTriggers,
		zoneTriggers:     resolveTriggers(cfg.SceneTriggers),
		dbLoadPendings:   make(map[string]*DBLoadPending),
		moveTickMs:       int64(cfg.MovementTickMs),
	}
	ss.serverCfg = cfg
	ss.serverNumID = cfg.ID
	ss.ListenAddr = cfg.ListenAddr
	ss.gatewayConns = make(map[string]*common.ConnWrapper)
	ss.outboundTransfers = make(map[string]*OutboundTransfer)
	ss.incomingTransfers = make(map[string]*IncomingTransfer)
	ss.peerMgr = NewWorldPeerMgr(ss, cfg)
	ss.rollbackTicks = maxMoveWindowMs / ss.moveTickMs
	if maxMoveWindowMs%ss.moveTickMs != 0 {
		ss.rollbackTicks++
	}

	if err := config.PlayerConfig().Load(cfg.PlayerConfigFile); err != nil {
		log.Fatalf("[world %s] player config %q failed to load: %v", id, cfg.PlayerConfigFile, err)
	}
	if err := config.MoveTransitions().Load(cfg.StateTransitionTableFile); err != nil {
		log.Fatalf("[world %s] state transition table %q failed to load: %v", id, cfg.StateTransitionTableFile, err)
	}
	if cfg.PhaseTableFile == "" {
		log.Fatalf("[world %s] phase_table_file is not configured", id)
	}
	if err := config.Phases().Load(cfg.PhaseTableFile); err != nil {
		log.Fatalf("[world %s] phase table %q failed to load: %v", id, cfg.PhaseTableFile, err)
	}
	validatePhaseConfig()
	ss.movePolicy = buildMovePolicy(ss.ServerID)
	logMovePolicy(ss.ServerID, ss.movePolicy)
	if err := config.StateConfig().Load(cfg.StateConfigFile); err != nil {
		log.Fatalf("[world %s] state config %q failed to load: %v", id, cfg.StateConfigFile, err)
	}

	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_WalkStartReq, ss.HandleWalkStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_RunStartReq, ss.HandleRunStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_SprintStartReq, ss.HandleSprintStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_JumpStartReq, ss.HandleJumpStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_DashStartReq, ss.HandleDashStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_RollStartReq, ss.HandleRollStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_StopStartReq, ss.HandleStopStartReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_MoveHaltReq, ss.HandleMoveHaltReq)
	common.Register(ss.Router(common.SrcGateway), common.Cli2Wd_MoveDirChangeReq, ss.HandleMoveDirChangeReq)
	common.Register(ss.Router(common.SrcGateway), common.Gw2Wd_DestroyEntityReq, ss.HandleDestroyEntityReq)
	common.Register(ss.Router(common.SrcGateway), common.Gw2Wd_CreateEntityReq, ss.HandleCreateEntityReq)
	common.Register(ss.Router(common.SrcGateway), common.Gw2Wd_ResumeEntityReq, ss.HandleResumeEntityReq)

	common.Register(ss.Router(common.SrcDbProxy), common.Db2Wd_LoadPlayerRsp, ss.HandleDbLoadPlayerRsp)
	common.Register(ss.Router(common.SrcDbProxy), common.Db2Wd_SavePlayerRsp, ss.HandleDbSavePlayerRsp)

	cr := ss.Router(common.SrcCentral)
	common.Register(cr, common.Srv2Srv_HelloRsp, ss.HandleCentralHelloRsp)
	common.Register(cr, common.Ct2Srv_ServerListRsp, ss.HandleCentralServerListRsp)
	common.Register(cr, common.Ct2Srv_NewDbProxyNotify, ss.HandleCentralNewDbProxyNotify)
	common.Register(cr, common.Ct2Srv_ShutdownNotify, ss.HandleCentralShutdownNotify)
	common.Register(cr, common.Ct2Srv_HeartbeatRsp, ss.NoopHeartbeat)
	common.Register(cr, common.Ct2Wd_NewWorldNotify, ss.HandleCentralNewWorldNotify)
	common.Register(cr, common.Ct2Wd_WorldOfflineNotify, ss.HandleCentralWorldOfflineNotify)
	common.Register(cr, common.Ct2Wd_TransferPrepareRsp, ss.HandleCentralTransferPrepareRsp)
	common.Register(cr, common.Ct2Wd_TransferIncomingNotify, ss.HandleCentralTransferIncomingNotify)
	common.Register(cr, common.Ct2Wd_TransferFinishNotify, ss.HandleCentralTransferFinishNotify)

	wr := ss.Router(common.SrcWorld)
	common.Register(wr, common.Wd2Wd_HeartbeatReq, ss.peerMgr.HandleHeartbeatReq)
	common.Register(wr, common.Wd2Wd_HeartbeatRsp, ss.peerMgr.HandleHeartbeatRsp)
	common.Register(wr, common.Wd2Wd_TransferEntityReq, ss.HandlePeerTransferEntityReq)
	common.Register(wr, common.Wd2Wd_TransferEntityRsp, ss.HandlePeerTransferEntityRsp)

	ss.OnPeerHello = ss.HandlePeerHello
	ss.OnDisconnect = ss.HandleConnDisconnect

	ss.Loop.OnTick = ss.OnTick
	ss.Loop.TickEvery = time.Duration(ss.moveTickMs) * time.Millisecond
	ss.lastAutosave = time.Now()
	return ss
}

func (ss *WorldServer) TickToMs(tick int64) int64 { return tick * ss.moveTickMs }

func (ss *WorldServer) MsToTick(ms int64) int64 {
	if ms < 0 {
		return 0
	}
	return ms / ss.moveTickMs
}

func (ss *WorldServer) NowTick() int64 { return ss.MsToTick(time.Now().UnixMilli()) }

func (ss *WorldServer) NormalizeInputTick(ts, nowMs int64) (int64, bool) {
	nowTick := ss.MsToTick(nowMs)
	if ts <= 0 {
		return nowTick, true
	}
	if ts > nowMs+maxMoveWindowMs {
		return 0, false
	}
	oldestMs := nowMs - maxMoveWindowMs
	if ts < oldestMs {
		ts = oldestMs
	}
	tick := ss.MsToTick(ts)
	if tick > nowTick {
		tick = nowTick
	}
	return tick, true
}

func (ss *WorldServer) TickMoves(nowTick int64) {
	for _, e := range ss.players {
		if !e.StateComponent.Simulates() {
			continue
		}
		e.MoveComponent.AdvanceEntityTo(nowTick)
	}
}

func (ss *WorldServer) OnTick() {
	now := time.Now()
	nowTick := ss.MsToTick(now.UnixMilli())
	ss.TickMoves(nowTick)
	ss.CheckZoneBoundaries(now)
	ss.CheckSceneTriggers(now)
	ss.ClearExpiredTransfers(now)
	ss.peerMgr.OnTick(now)
	ss.CheckTransferTimeouts(now)

	for account, pend := range ss.dbLoadPendings {
		if now.After(pend.deadline) {
			delete(ss.dbLoadPendings, account)
			log.Printf("[world %s] LoadPlayer timeout for account=%s, gateway will roll back", ss.ServerID, account)
		}
	}

	if now.Sub(ss.lastAutosave) >= autosaveInterval {
		ss.lastAutosave = now
		ss.AutosaveAll()
	}

	if ss.shutdownFlushing && now.After(ss.shutdownDeadline) {
		ss.shutdownFlushing = false
		log.Printf("[world %s] player flush incomplete before shutdown", ss.ServerID)
		ss.SendToCentralMsg(common.Srv2Ct_ShutdownAck, &common.ShutdownAck{ServerId: ss.ServerID})
		go ss.Stop()
	}
}

func (ss *WorldServer) HandleMoveStart(conn *common.ConnWrapper, playerID uint64, to pb.MoveState, ts int64, dirX, dirZ float64) {
	entity, ok := ss.players[playerID]
	var rsp *common.MoveRsp
	var logX, logY, logZ float64
	var logLayer int
	var logAccepted bool
	if ok {
		nowMs := time.Now().UnixMilli()
		tick, valid := ss.NormalizeInputTick(ts, nowMs)
		if !valid {
			rsp = &common.MoveRsp{Success: false, PlayerId: playerID, X: entity.X, Z: entity.Z, Y: entity.Y, Message: "移动时间戳非法", AckTimeMs: entity.LastMoveTimeMs, AckTick: ss.MsToTick(entity.LastMoveTimeMs)}
			FillMoveRspState(rsp, entity.MoveComponent.CaptureEntitySnapshot())
		} else {
			in := MoveInput{
				Tick:  tick,
				Kind:  moveInputStart,
				State: to,
				DirX:  dirX,
				DirZ:  dirZ,
			}
			accepted, msg, snap := entity.InputComponent.ProcessMoveInput(in)
			if !accepted {
				rsp = &common.MoveRsp{Success: false, PlayerId: playerID, X: entity.X, Z: entity.Z, Y: entity.Y, Message: msg, AckTimeMs: entity.LastMoveTimeMs, AckTick: ss.MsToTick(entity.LastMoveTimeMs)}
				FillMoveRspState(rsp, entity.MoveComponent.CaptureEntitySnapshot())
			} else {
				ackMs := ss.TickToMs(tick)
				rsp = &common.MoveRsp{Success: true, PlayerId: playerID, X: entity.X, Z: entity.Z, Y: entity.Y, Message: "移动开始", AckTimeMs: ackMs, AckTick: tick}
				FillMoveRspState(rsp, snap)
				logAccepted = true
				logX, logY, logZ = snap.X, snap.Y, snap.Z
				logLayer = snap.VoxelK
			}
		}
	} else {
		rsp = &common.MoveRsp{Success: false, PlayerId: playerID, Message: "实体不存在"}
	}

	if ok && entity.StateComponent.SendsMoveRsp() {
		common.SendMsg(conn, common.Wd2Cli_MoveRsp, rsp)
	}
	if logAccepted {
		log.Printf("[world %s] player %d move state -> %s at (%.2f, %.2f, %.2f) layer=%d",
			ss.ServerID, playerID, pb.MoveState_name[int32(to)], logX, logZ, logY, logLayer)
	}
}

func (ss *WorldServer) HandleWalkStartReq(conn *common.ConnWrapper, req *common.WalkStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventWalk], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleRunStartReq(conn *common.ConnWrapper, req *common.RunStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventRun], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleSprintStartReq(conn *common.ConnWrapper, req *common.SprintStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventSprint], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleJumpStartReq(conn *common.ConnWrapper, req *common.JumpStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventJump], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleDashStartReq(conn *common.ConnWrapper, req *common.DashStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventDash], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleRollStartReq(conn *common.ConnWrapper, req *common.RollStartReq) {
	ss.HandleMoveStart(conn, req.PlayerId, ss.movePolicy.LowerTargets[MoveEventRoll], req.ServerTimeMs, float64(req.Dir.X), float64(req.Dir.Z))
}

func (ss *WorldServer) HandleStopStartReq(conn *common.ConnWrapper, req *common.StopStartReq) {
	switch req.StopKind {
	case pb.MoveState_MOVE_STOP_LIGHT, pb.MoveState_MOVE_STOP_MED, pb.MoveState_MOVE_STOP_HARD:
		ss.HandleMoveStart(conn, req.PlayerId, req.StopKind, req.ServerTimeMs, 0, 0)
	default:
		rsp := &common.MoveRsp{Success: false, PlayerId: req.PlayerId, Message: "无效的停止强度"}
		common.SendMsg(conn, common.Wd2Cli_MoveRsp, rsp)
	}
}

func (ss *WorldServer) HandleMoveHaltReq(conn *common.ConnWrapper, req *common.MoveHaltReq) {
	entity, ok := ss.players[req.PlayerId]
	var rsp *common.MoveRsp
	if ok {
		nowMs := time.Now().UnixMilli()
		tick, valid := ss.NormalizeInputTick(req.ServerTimeMs, nowMs)
		if !valid {

			tick = ss.MsToTick(nowMs)
		}
		in := MoveInput{Tick: tick, Kind: moveInputHalt}
		accepted, msg, snap := entity.InputComponent.ProcessMoveInput(in)
		if !accepted {
			rsp = &common.MoveRsp{Success: false, PlayerId: req.PlayerId, X: entity.X, Z: entity.Z, Y: entity.Y, Message: msg, AckTimeMs: entity.LastMoveTimeMs, AckTick: ss.MsToTick(entity.LastMoveTimeMs)}
			FillMoveRspState(rsp, entity.MoveComponent.CaptureEntitySnapshot())
		} else {
			ackMs := ss.TickToMs(tick)
			rsp = &common.MoveRsp{Success: true, PlayerId: req.PlayerId, X: entity.X, Z: entity.Z, Y: entity.Y, Message: "停止", AckTimeMs: ackMs, AckTick: tick}
			FillMoveRspState(rsp, snap)
		}
	} else {
		rsp = &common.MoveRsp{Success: false, PlayerId: req.PlayerId, Message: "实体不存在"}
	}

	if ok && entity.StateComponent.SendsMoveRsp() {
		common.SendMsg(conn, common.Wd2Cli_MoveRsp, rsp)
	}
}

func (ss *WorldServer) HandleMoveDirChangeReq(conn *common.ConnWrapper, req *common.MoveDirChangeReq) {
	entity, ok := ss.players[req.PlayerId]
	var rsp *common.MoveRsp
	if ok {
		nowMs := time.Now().UnixMilli()
		tick, valid := ss.NormalizeInputTick(req.ServerTimeMs, nowMs)
		if valid {
			in := MoveInput{
				Tick: tick,
				Kind: moveInputDirChange,
				DirX: float64(req.Dir.X),
				DirZ: float64(req.Dir.Z),
			}
			accepted, msg, snap := entity.InputComponent.ProcessMoveInput(in)
			if accepted {
				rsp = &common.MoveRsp{Success: true, PlayerId: req.PlayerId, X: entity.X, Z: entity.Z, Y: entity.Y, Message: "方向变更", AckTimeMs: ss.TickToMs(tick), AckTick: tick}
				FillMoveRspState(rsp, snap)
			} else {
				rsp = &common.MoveRsp{Success: false, PlayerId: req.PlayerId, X: entity.X, Z: entity.Z, Y: entity.Y, Message: msg, AckTimeMs: entity.LastMoveTimeMs, AckTick: ss.MsToTick(entity.LastMoveTimeMs)}
				FillMoveRspState(rsp, entity.MoveComponent.CaptureEntitySnapshot())
			}
		} else {
			rsp = &common.MoveRsp{Success: false, PlayerId: req.PlayerId, X: entity.X, Z: entity.Z, Y: entity.Y, Message: "移动时间戳非法", AckTimeMs: entity.LastMoveTimeMs, AckTick: ss.MsToTick(entity.LastMoveTimeMs)}
			FillMoveRspState(rsp, entity.MoveComponent.CaptureEntitySnapshot())
		}
	} else {
		rsp = &common.MoveRsp{Success: false, PlayerId: req.PlayerId, Message: "实体不存在"}
	}

	if ok && entity.StateComponent.SendsMoveRsp() {
		common.SendMsg(conn, common.Wd2Cli_MoveRsp, rsp)
	}
}

func (ss *WorldServer) HandleDestroyEntityReq(conn *common.ConnWrapper, req *common.DestroyEntityReq) {
	entity, ok := ss.players[req.PlayerId]
	if !ok {
		rsp := common.DestroyEntityRsp{Success: false, PlayerId: req.PlayerId, Message: "entity not found", SessionId: req.SessionId}
		common.SendMsg(conn, common.Wd2Gw_DestroyEntityRsp, &rsp)
		return
	}

	if (entity.GatewayID != "" && req.GatewayId != "" && entity.GatewayID != req.GatewayId) ||
		(entity.SessionID != "" && req.SessionId != "" && entity.SessionID != req.SessionId) {
		log.Printf("[world %s] reject stale destroy for player %d: owner gateway=%s session=%s, request gateway=%s session=%s",
			ss.ServerID, req.PlayerId, entity.GatewayID, entity.SessionID, req.GatewayId, req.SessionId)
		rsp := common.DestroyEntityRsp{Success: false, PlayerId: req.PlayerId, Message: "stale session", SessionId: entity.SessionID}
		common.SendMsg(conn, common.Wd2Gw_DestroyEntityRsp, &rsp)
		return
	}

	saved := entity
	ss.DetachPlayer(entity)

	rsp := common.DestroyEntityRsp{Success: true, PlayerId: req.PlayerId, Message: "destroyed", SessionId: saved.SessionID}
	common.SendMsg(conn, common.Wd2Gw_DestroyEntityRsp, &rsp)
	log.Printf("[world %s] player %d session %s entity destroyed", ss.ServerID, req.PlayerId, saved.SessionID)
}
func (ss *WorldServer) ResumePlayerEntity(conn *common.ConnWrapper, req *common.CreateEntityReq, entity *Character) {
	oldGateway, oldSession := entity.GatewayID, entity.SessionID
	if oldGateway != req.GatewayId || oldSession != req.SessionId {
		entity.GatewayID = req.GatewayId
		entity.SessionID = req.SessionId
	}
	entity.GatewayConn = conn

	var sceneID int64
	var width, height float64
	if entity.Scene != nil {
		sceneID = int64(entity.Scene.SceneID)
		width = entity.Scene.Width
		height = entity.Scene.Height
	}

	rsp := common.CreateEntityRsp{
		Success:   true,
		PlayerId:  entity.PlayerID,
		Account:   entity.Account,
		X:         entity.X,
		Z:         entity.Z,
		Width:     width,
		Height:    height,
		Message:   "resumed",
		SceneId:   sceneID,
		SessionId: req.SessionId,
	}
	common.SendMsg(conn, common.Wd2Gw_CreateEntityRsp, &rsp)
	log.Printf("[world %s] player %d (account=%s) session=%s resumed at (%.1f, %.1f), old gateway=%s old session=%s",
		ss.ServerID, entity.PlayerID, entity.Account, req.SessionId, entity.X, entity.Z, oldGateway, oldSession)
}
func (ss *WorldServer) HandleResumeEntityReq(conn *common.ConnWrapper, req *common.ResumeEntityReq) {
	if req.GatewayId == "" || req.SessionId == "" {
		rsp := common.ResumeEntityRsp{Success: false, Message: "invalid owner", PlayerId: req.PlayerId, SessionId: req.SessionId}
		common.SendMsg(conn, common.Wd2Gw_ResumeEntityRsp, &rsp)
		return
	}
	entity, ok := ss.players[req.PlayerId]
	if !ok {
		rsp := common.ResumeEntityRsp{Success: false, Message: "entity not found", PlayerId: req.PlayerId, SessionId: req.SessionId}
		common.SendMsg(conn, common.Wd2Gw_ResumeEntityRsp, &rsp)
		return
	}

	oldGateway, oldSession := entity.GatewayID, entity.SessionID
	entity.GatewayID = req.GatewayId
	entity.SessionID = req.SessionId
	entity.GatewayConn = conn

	var sceneID int64
	var width, height float64
	if entity.Scene != nil {
		sceneID = int64(entity.Scene.SceneID)
		width = entity.Scene.Width
		height = entity.Scene.Height
	}
	rsp := common.ResumeEntityRsp{
		Success:   true,
		Message:   "resumed",
		PlayerId:  entity.PlayerID,
		SessionId: req.SessionId,
		SceneId:   sceneID,
		X:         entity.X,
		Z:         entity.Z,
		Width:     width,
		Height:    height,
	}
	common.SendMsg(conn, common.Wd2Gw_ResumeEntityRsp, &rsp)
	log.Printf("[world %s] player %d session=%s resumed from gateway=%s session=%s at (%.1f, %.1f)",
		ss.ServerID, entity.PlayerID, req.SessionId, oldGateway, oldSession, entity.X, entity.Z)
}
func (ss *WorldServer) HandleCreateEntityReq(conn *common.ConnWrapper, req *common.CreateEntityReq) {
	log.Printf("[world %s] creating player: account=%s gateway=%s session=%s", ss.ServerID, req.Account, req.GatewayId, req.SessionId)

	if entity, ok := ss.playersByAccount[req.Account]; ok {
		delete(ss.dbLoadPendings, req.Account)
		ss.ResumePlayerEntity(conn, req, entity)
		return
	}

	if ss.dbConn == nil {
		ss.CreateEntityLocal(conn, req.Account, req.GatewayId, req.SessionId)
		return
	}

	pend := &DBLoadPending{
		conn:      conn,
		account:   req.Account,
		gatewayID: req.GatewayId,
		sessionID: req.SessionId,
		deadline:  time.Now().Add(loadPlayerTimeout),
	}
	ss.dbLoadPendings[req.Account] = pend

	if err := ss.ForwardMsgToDb(common.Wd2Db_LoadPlayerReq, &common.LoadPlayerReq{Account: req.Account}); err != nil {
		delete(ss.dbLoadPendings, req.Account)
		ss.CreateEntityLocal(conn, req.Account, req.GatewayId, req.SessionId)
		return
	}
}

func (ss *WorldServer) HandleDbLoadPlayerRsp(_ *common.ConnWrapper, rsp *common.LoadPlayerRsp) {
	pend, ok := ss.dbLoadPendings[rsp.Account]
	if ok {
		delete(ss.dbLoadPendings, rsp.Account)
	}
	if !ok {
		return
	}

	if rsp.PlayerId == 0 {
		log.Printf("[world %s] LoadPlayerRsp had no id for account=%s: %s; falling back",
			ss.ServerID, rsp.Account, rsp.Message)
		ss.CreateEntityLocal(pend.conn, rsp.Account, pend.gatewayID, pend.sessionID)
		return
	}

	sceneLookup := config.SceneID(rsp.SceneId)
	if !sceneLookup.Valid() && rsp.LegacyScene != "" {
		if entry, ok := config.SceneConfig().GetByName(rsp.LegacyScene); ok {
			sceneLookup = config.SceneIDFromMain(entry.MainID, config.MainInstance)
		}
	}
	sc := ss.sceneMgr.GetOrCreate(sceneLookup)
	resume := rsp.Found && sceneLookup == sc.SceneID
	x, z, k := sc.SpawnPosition(resume, rsp.X, rsp.Z)
	entity := ss.NewCharacter(sc, PhaseActive)
	entity.PlayerID = rsp.PlayerId
	entity.Account = rsp.Account
	entity.GatewayID = pend.gatewayID
	entity.SessionID = pend.sessionID
	entity.GatewayConn = pend.conn
	entity.X, entity.Z, entity.VoxelK = x, z, k
	if sc.voxelGrid != nil {
		entity.Y = sc.voxelGrid.SurfaceHeight(x, z, k)
	}
	entity.MoveComponent.InitEntityTimeline()
	ss.ReplacePlayerEntity(entity)

	width, height := sc.Width, sc.Height
	createRsp := common.CreateEntityRsp{
		Success:   true,
		PlayerId:  rsp.PlayerId,
		Account:   rsp.Account,
		X:         x,
		Z:         z,
		Width:     width,
		Height:    height,
		Message:   "created",
		SceneId:   int64(sc.SceneID),
		SessionId: pend.sessionID,
	}
	common.SendMsg(pend.conn, common.Wd2Gw_CreateEntityRsp, &createRsp)
	log.Printf("[world %s] player %d (account=%s) session=%s loaded at (%.1f, %.1f) found=%v",
		ss.ServerID, rsp.PlayerId, rsp.Account, pend.sessionID, x, z, rsp.Found)
}

func (ss *WorldServer) CreateEntityLocal(conn *common.ConnWrapper, account, gatewayID, sessionID string) {
	ss.playerCounter++
	playerID := uint64(ss.serverNumID)*10000 + ss.playerCounter

	sc := ss.sceneMgr.GetOrCreate(ss.sceneMgr.defaultScene)
	x, z, k := sc.SpawnPosition(false, 0, 0)
	entity := ss.NewCharacter(sc, PhaseActive)
	entity.PlayerID = playerID
	entity.Account = account
	entity.GatewayID = gatewayID
	entity.SessionID = sessionID
	entity.GatewayConn = conn
	entity.X, entity.Z, entity.VoxelK = x, z, k
	if sc.voxelGrid != nil {
		entity.Y = sc.voxelGrid.SurfaceHeight(x, z, k)
	}
	entity.MoveComponent.InitEntityTimeline()
	ss.ReplacePlayerEntity(entity)

	width, height := sc.Width, sc.Height
	rsp := common.CreateEntityRsp{
		Success:   true,
		PlayerId:  playerID,
		Account:   account,
		X:         entity.X,
		Z:         entity.Z,
		Width:     width,
		Height:    height,
		Message:   "created local fallback",
		SceneId:   int64(sc.SceneID),
		SessionId: sessionID,
	}
	common.SendMsg(conn, common.Wd2Gw_CreateEntityRsp, &rsp)
	log.Printf("[world %s] player %d (account=%s) session=%s created locally at (%.1f, %.1f)",
		ss.ServerID, playerID, account, sessionID, entity.X, entity.Z)
}

func (ss *WorldServer) DetachPlayer(entity *Character) {
	if entity == nil {
		return
	}
	delete(ss.players, entity.PlayerID)
	if entity.Account != "" && ss.playersByAccount[entity.Account] == entity {
		delete(ss.playersByAccount, entity.Account)
	}
	if entity.Scene != nil {
		delete(entity.Scene.Players, entity.PlayerID)
	}
	ss.SavePlayer(entity)
}

func (ss *WorldServer) ReplacePlayerEntity(entity *Character) {
	if old, ok := ss.players[entity.PlayerID]; ok && old != entity {
		ss.DetachPlayer(old)
	}
	if old, ok := ss.playersByAccount[entity.Account]; ok && old != entity {
		ss.DetachPlayer(old)
	}
	entity.Scene.Players[entity.PlayerID] = entity
	ss.players[entity.PlayerID] = entity
	ss.playersByAccount[entity.Account] = entity
}
func (ss *WorldServer) HandleDbSavePlayerRsp(_ *common.ConnWrapper, rsp *common.SavePlayerRsp) {
	if rsp.ReqId == 0 {

		if !rsp.Success {
			log.Printf("[world %s] dbproxy save error: %s", ss.ServerID, rsp.Message)
		}
		return
	}

	if ss.shutdownFlushing && rsp.ReqId == ss.shutdownReqID {
		ss.shutdownFlushing = false
		log.Printf("[world %s] flushed players to dbproxy, shutting down", ss.ServerID)
		ss.SendToCentralMsg(common.Srv2Ct_ShutdownAck, &common.ShutdownAck{ServerId: ss.ServerID})
		go ss.Stop()
	}
}

func (ss *WorldServer) NoopHeartbeat(_ *common.ConnWrapper, _ *common.HeartbeatRsp) {}

func (ss *WorldServer) HandleCentralHelloRsp(_ *common.ConnWrapper, rsp *common.HelloRsp) {
	if !rsp.Success {
		log.Printf("[world %s] hello rejected: %s", ss.ServerID, rsp.Message)
		return
	}
	log.Printf("[world %s] registered: %s", ss.ServerID, rsp.Message)

	ss.SendToCentralMsg(common.Srv2Ct_ServerListReq, &common.ServerListReq{Type: common.ServerDbProxy})
	ss.SendToCentralMsg(common.Srv2Ct_ServerListReq, &common.ServerListReq{Type: common.ServerWorld})
}

func (ss *WorldServer) HandleCentralServerListRsp(_ *common.ConnWrapper, rsp *common.ServerListRsp) {
	for _, e := range rsp.Servers {
		switch e.ServerType {
		case common.ServerDbProxy:
			ss.ConnectToDb(e.ServerId, e.ListenAddr)
		case common.ServerWorld:
			ss.peerMgr.AddRoute(e.ServerId, e.ListenAddr)
		}
	}
}

func (ss *WorldServer) HandleCentralNewDbProxyNotify(_ *common.ConnWrapper, entry *common.ServerEntry) {
	ss.ConnectToDb(entry.ServerId, entry.ListenAddr)
}

func (ss *WorldServer) HandleCentralNewWorldNotify(_ *common.ConnWrapper, entry *common.ServerEntry) {
	if entry.ServerType == common.ServerWorld && entry.ServerId != ss.ServerID {
		ss.peerMgr.AddRoute(entry.ServerId, entry.ListenAddr)
	}
}

func (ss *WorldServer) HandleCentralWorldOfflineNotify(_ *common.ConnWrapper, entry *common.ServerEntry) {
	if entry.ServerType == common.ServerWorld && entry.ServerId != ss.ServerID {
		ss.peerMgr.RemoveRoute(entry.ServerId)
	}
}

func (ss *WorldServer) HandlePeerHello(conn *common.ConnWrapper, req *common.HelloReq) *common.HelloRsp {
	switch req.ServerType {
	case common.ServerWorld:
		return ss.peerMgr.HandlePeerHello(conn, req)
	case common.ServerGateway:
		ss.gatewayConns[req.ServerId] = conn
		return &common.HelloRsp{Success: true, Message: "gateway registered", Registered: true}
	default:
		return &common.HelloRsp{Success: false, Message: "unsupported peer type"}
	}
}

func (ss *WorldServer) HandleConnDisconnect(conn *common.ConnWrapper) {
	switch conn.PeerType {
	case common.ServerWorld:
		ss.peerMgr.HandleDisconnect(conn)
	case common.ServerGateway:
		for id, c := range ss.gatewayConns {
			if c == conn {
				delete(ss.gatewayConns, id)
			}
		}
	}
}

func (ss *WorldServer) HandleCentralShutdownNotify(_ *common.ConnWrapper, notify *common.ShutdownNotify) {
	ss.HandleShutdown(notify)
}

func (ss *WorldServer) HandleShutdown(notify *common.ShutdownNotify) {
	log.Printf("[world %s] shutdown requested: %s", ss.ServerID, notify.Reason)
	if ss.shutdownFlushing {
		return
	}

	players := make([]*common.PlayerData, 0, len(ss.players))
	for _, e := range ss.players {
		if !e.StateComponent.SavesToDb() {
			continue
		}
		players = append(players, &common.PlayerData{PlayerId: e.PlayerID, Account: e.Account, X: e.X, Z: e.Z, SceneId: int64(entitySceneID(e))})
	}
	if len(players) == 0 {
		ss.SendToCentralMsg(common.Srv2Ct_ShutdownAck, &common.ShutdownAck{ServerId: ss.ServerID})
		go ss.Stop()
		return
	}

	ss.shutdownReqID++
	req := &common.SavePlayerReq{ReqId: ss.shutdownReqID, Players: players}
	if err := ss.ForwardMsgToDb(common.Wd2Db_SavePlayerReq, req); err != nil {
		log.Printf("[world %s] shutdown flush send failed: %v", ss.ServerID, err)
		ss.SendToCentralMsg(common.Srv2Ct_ShutdownAck, &common.ShutdownAck{ServerId: ss.ServerID})
		go ss.Stop()
		return
	}
	ss.shutdownFlushing = true
	ss.shutdownDeadline = time.Now().Add(5 * time.Second)
	log.Printf("[world %s] flushing %d players to dbproxy", ss.ServerID, len(players))
}

func (ss *WorldServer) ForwardMsgToDb(msgType common.MessageType, m proto.Message) error {
	data, err := common.MarshalHelper(m)
	if err != nil {
		return err
	}
	if ss.dbConn == nil {
		return fmt.Errorf("dbproxy not connected")
	}
	return ss.dbConn.Send(common.Message{Type: msgType, Data: data})
}

func (ss *WorldServer) ConnectToDb(dbID, dbAddr string) {
	ss.dbMu.Lock()
	ss.dbID = dbID
	ss.dbAddr = dbAddr
	if ss.dbConn != nil || ss.dbConnecting {
		ss.dbMu.Unlock()
		return
	}
	ss.dbConnecting = true
	ss.dbMu.Unlock()

	go ss.DbConnectLoop()
}

func (ss *WorldServer) DbConnectLoop() {
	backoff := time.Second
	for {
		select {
		case <-ss.Done():
			ss.SetDBConnecting(false)
			return
		default:
		}

		ss.dbMu.Lock()
		dbID, dbAddr := ss.dbID, ss.dbAddr
		ss.dbMu.Unlock()
		if dbAddr == "" {
			ss.SetDBConnecting(false)
			return
		}

		conn, err := net.DialTimeout("tcp", dbAddr, 5*time.Second)
		if err != nil {
			log.Printf("[world %s] failed to connect to dbproxy %s at %s: %v, retry in %v", ss.ServerID, dbID, dbAddr, err, backoff)
			select {
			case <-ss.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}

		result := make(chan bool, 1)
		posted := ss.Loop.Post(common.Event{Kind: common.EventDefer, Fn: func() {
			if ss.dbConn != nil {
				_ = conn.Close()
				ss.SetDBConnecting(false)
				result <- true
				return
			}
			cw := common.NewConnWrapper(conn)
			cw.PeerType = common.ServerDbProxy
			ss.dbConn = cw
			ss.SetDBConnecting(false)
			log.Printf("[world %s] connected to dbproxy %s at %s", ss.ServerID, dbID, dbAddr)
			ss.SendHello(cw)
			go ss.DbReadLoop(cw)
			result <- true
		}})
		if !posted {
			_ = conn.Close()
			ss.SetDBConnecting(false)
			return
		}
		if <-result {
			return
		}
	}
}

func (ss *WorldServer) SetDBConnecting(value bool) {
	ss.dbMu.Lock()
	ss.dbConnecting = value
	ss.dbMu.Unlock()
}

func (ss *WorldServer) DbReadLoop(cw *common.ConnWrapper) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[world %s] DbReadLoop panic recovered: %v", ss.ServerID, r)
		}
	}()
	for {
		msg, err := common.ReadMessage(cw.Conn)
		if err != nil {
			ss.Loop.Defer(func() {
				if ss.dbConn == cw {
					_ = ss.dbConn.Close()
					ss.dbConn = nil
					log.Printf("[world %s] dbproxy connection lost: %v", ss.ServerID, err)
				}
				ss.SetDBConnecting(false)
				ss.ConnectToDb(ss.dbID, ss.dbAddr)
			})
			return
		}
		if !ss.Loop.Post(common.Event{Kind: common.EventMessage, Conn: cw, Msg: msg}) {
			cw.Close()
			ss.Loop.Defer(func() {
				if ss.dbConn == cw {
					ss.dbConn = nil
				}
				ss.SetDBConnecting(false)
				ss.ConnectToDb(ss.dbID, ss.dbAddr)
			})
			return
		}
	}
}
func entitySceneID(e *Character) config.SceneID {
	if e.Scene == nil {
		return 0
	}
	return e.Scene.SceneID
}

func (ss *WorldServer) SavePlayer(e *Character) {
	req := &common.SavePlayerReq{
		Players: []*common.PlayerData{
			{PlayerId: e.PlayerID, Account: e.Account, X: e.X, Z: e.Z, SceneId: int64(entitySceneID(e))},
		},
	}
	if err := ss.ForwardMsgToDb(common.Wd2Db_SavePlayerReq, req); err != nil {
		log.Printf("[world %s] save player %d failed: %v", ss.ServerID, e.PlayerID, err)
	}
}

func (ss *WorldServer) AutosaveAll() {
	players := make([]*common.PlayerData, 0, len(ss.players))
	for _, e := range ss.players {
		if !e.StateComponent.SavesToDb() {
			continue
		}
		players = append(players, &common.PlayerData{
			PlayerId: e.PlayerID, Account: e.Account, X: e.X, Z: e.Z, SceneId: int64(entitySceneID(e)),
		})
	}
	if len(players) == 0 {
		return
	}
	if err := ss.ForwardMsgToDb(common.Wd2Db_SavePlayerReq, &common.SavePlayerReq{Players: players}); err != nil {
		log.Printf("[world %s] autosave failed: %v", ss.ServerID, err)
		return
	}
	log.Printf("[world %s] autosaved %d players", ss.ServerID, len(players))
}
