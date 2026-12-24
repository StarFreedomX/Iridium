import type { FestivalId } from "./calendar";
import type { FestivalSceneDef } from "./types";

const LOADERS: Record<FestivalId, () => Promise<{ default: FestivalSceneDef }>> = {
  "spring-festival": () => import("./scenes/spring-festival"),
  lantern: () => import("./scenes/lantern"),
  qingming: () => import("./scenes/qingming"),
  duanwu: () => import("./scenes/duanwu"),
  qixi: () => import("./scenes/qixi"),
  midautumn: () => import("./scenes/midautumn"),
  chongyang: () => import("./scenes/chongyang"),
  halloween: () => import("./scenes/halloween"),
  dongzhi: () => import("./scenes/dongzhi"),
  christmas: () => import("./scenes/christmas"),
};

const cache = new Map<FestivalId, FestivalSceneDef>();
const pending = new Map<FestivalId, Promise<FestivalSceneDef>>();

export function getCachedScene(id: FestivalId): FestivalSceneDef | undefined {
  return cache.get(id);
}

export function loadFestivalScene(id: FestivalId): Promise<FestivalSceneDef> {
  const hit = cache.get(id);
  if (hit) return Promise.resolve(hit);
  let p = pending.get(id);
  if (!p) {
    p = LOADERS[id]().then((mod) => {
      cache.set(id, mod.default);
      pending.delete(id);
      return mod.default;
    });
    pending.set(id, p);
  }
  return p;
}
