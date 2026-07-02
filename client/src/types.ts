// Wire types shared with the Go server (see server/proto and server/sim).

export interface Vec2 {
  x: number;
  y: number;
}

export interface Config {
  tickHz: number;
  arenaRadius: number;
  playerRadius: number;
  maxSpeed: number;
  moveAccel: number;
  friction: number;
  dashImpulse: number;
  dashCooldown: number;
  dashHitRange: number;
  dashHitImpulse: number;
  maxHealth: number;
  collisionDamage: number;
  spawnRadius: number;
}

export interface Action {
  move: Vec2;
  dash: boolean;
}

export interface PlayerState {
  id: string;
  name?: string;
  pos: Vec2;
  vel: Vec2;
  health: number;
  alive: boolean;
  dashCd: number;
  lastProcessedSeq: number;
}

export interface OddsEntry {
  id: string;
  prob: number;
}

export interface WelcomeMsg {
  type: "welcome";
  playerId: string;
  config: Config;
}

export interface SnapshotMsg {
  type: "snapshot";
  roomId: string;
  tick: number;
  serverTimeMs: number;
  players: PlayerState[];
  odds: OddsEntry[];
}

export interface StatusMsg {
  type: "status";
  state: string;
  roomId?: string;
  winnerId?: string;
  players?: number;
  message?: string;
}

export type ServerMsg = WelcomeMsg | SnapshotMsg | StatusMsg;

export interface InputMsg {
  type: "input";
  seq: number;
  tick: number;
  viewTick: number;
  move: Vec2;
  dash: boolean;
}
