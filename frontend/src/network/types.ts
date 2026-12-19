export interface Position {
  x: number;
  y: number;
}

export interface Tile {
  grid_x: number;
  grid_y: number;
  kind: 'grass' | 'forest' | 'rock' | 'water';
}

export interface Unit {
  id: string;
  kind: 'player' | 'tree' | 'apple' | 'stone' | 'fiber' | 'wood' | 'wolf' | 'campfire' | 'chest' | 'workbench' | 'shelter' | 'farm' | 'drop';
  grid_x: number;
  grid_y: number;
  name: string;
  model: string;
  hp: number;
  stack_level: number;
  online?: boolean;
  owned?: boolean;
  needed?: Record<string,number>;
  satiety?: number;
  water?: number;
  stamina?: number;
  weight?: number;
  capacity?: number;
  inventory?: Record<string, number>;
  action_queue?: string[];
  auto?: 'off' | 'survive' | 'wood' | 'apple';
  home?: Position;
  progress?: number;
  remaining?: number;
  automatic?: boolean;
  quota?: number;
  path?: Position[];
  equipment?: string;
  completed?: string[];
  paused?: boolean;
  apples?: number;
}

export interface Action {
  unit_id: string;
  action: string;
  x: number;
  y: number;
  target_x: number;
  target_y: number;
  success: boolean;
  text?: string;
  message: string;
  request_id?: string;
}

export interface Death {
  unit_id: string;
  kind: string;
  grid_x: number;
  grid_y: number;
  cause: string;
}

export interface WorldState {
  tick: number;
  size: number;
  tiles: Tile[];
  units: Unit[];
  actions: Action[];
  deaths: Death[];
}

export interface Frame {
  type: 'snapshot' | 'delta';
  seq: number;
  tick: number;
  size: number;
  tiles?: Tile[] | null;
  units?: Unit[] | null;
  actions?: Action[] | null;
  deaths?: Death[] | null;
  removed?: string[] | null;
}
