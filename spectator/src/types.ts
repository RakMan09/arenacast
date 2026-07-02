export interface Vec2 {
  x: number;
  y: number;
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
  message?: string;
}

export interface Config {
  arenaRadius: number;
  playerRadius: number;
  maxHealth: number;
}

export interface WelcomeMsg {
  type: "welcome";
  playerId: string;
  config: Config;
}

export type ServerMsg = SnapshotMsg | StatusMsg | WelcomeMsg;

export interface Stats {
  waiting: number;
  activeRooms: number;
  matchesPlayed: number;
  oddsSamples: number;
  brier: number;
  logLoss: number;
}
