// physics.ts mirrors server/sim.StepPlayer EXACTLY so that client-side prediction
// produces the same result as the authoritative server. Any change here must be
// matched in the Go code (and vice versa) or prediction will diverge.

import type { Action, Config, PlayerState, Vec2 } from "./types";

export const v = (x = 0, y = 0): Vec2 => ({ x, y });
export const add = (a: Vec2, b: Vec2): Vec2 => ({ x: a.x + b.x, y: a.y + b.y });
export const sub = (a: Vec2, b: Vec2): Vec2 => ({ x: a.x - b.x, y: a.y - b.y });
export const scale = (a: Vec2, s: number): Vec2 => ({ x: a.x * s, y: a.y * s });
export const len = (a: Vec2): number => Math.hypot(a.x, a.y);
export const lenSq = (a: Vec2): number => a.x * a.x + a.y * a.y;

export function norm(a: Vec2): Vec2 {
  const l = len(a);
  return l === 0 ? v() : { x: a.x / l, y: a.y / l };
}

export function clampLen(a: Vec2, max: number): Vec2 {
  const l = len(a);
  if (l <= max || l === 0) return a;
  return scale(a, max / l);
}

export function lerp(a: Vec2, b: Vec2, t: number): Vec2 {
  return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t };
}

// stepPlayer advances a single player by dt seconds given an action. It must be
// identical to server/sim.StepPlayer.
export function stepPlayer(p: PlayerState, act: Action, dt: number, cfg: Config): void {
  if (!p.alive) return;

  if (p.dashCd > 0) {
    p.dashCd -= dt;
    if (p.dashCd < 0) p.dashCd = 0;
  }

  const dir = clampLen(act.move, 1);
  if (lenSq(dir) > 0) {
    p.vel = add(p.vel, scale(dir, cfg.moveAccel * dt));
  }

  if (act.dash && p.dashCd <= 0) {
    let dashDir = dir;
    if (lenSq(dashDir) === 0) dashDir = norm(p.vel);
    if (lenSq(dashDir) > 0) {
      p.vel = add(p.vel, scale(dashDir, cfg.dashImpulse));
      p.dashCd = cfg.dashCooldown;
    }
  }

  let damp = 1 - cfg.friction * dt;
  if (damp < 0) damp = 0;
  p.vel = scale(p.vel, damp);

  p.pos = add(p.pos, scale(p.vel, dt));
}

export function clonePlayer(p: PlayerState): PlayerState {
  return {
    ...p,
    pos: { ...p.pos },
    vel: { ...p.vel },
  };
}
