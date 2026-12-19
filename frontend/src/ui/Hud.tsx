import { createEffect, createMemo, createSignal, For, on, onMount, Show } from 'solid-js';
import type { Unit } from '../network/types';
import type { Session } from '../network/WebSocketClient';
import { actionName, animal, clock, hints, label, recipes, steps, t } from './catalog';
import { Icon } from './Icon';
import { Face } from './Menu';
import { feedback, nextStep, progressCount } from './Panels';

const stats = [
  ['hp','heart','生命','Health'],
  ['stamina','bolt','体力','Stamina'],
  ['satiety','apple','饱食','Food'],
  ['water','water','水分','Water']
] as const;

export function Status(props:{session:Session; open:()=>void; guide:()=>void}) {
  const s = props.session;
  const me = s.me;
  const warning = () => {
    const u = me();
    if (!u) return;
    if ((u.water || 0) <= 25) return t('口渴 · 点击寻找水源','Thirsty · Find water');
    if ((u.satiety || 0) <= 25) return t('饥饿 · 点击进食','Hungry · Eat');
    if (u.hp <= 30) return t('生命垂危 · 在营火旁休息','Low health · Rest at a fire');
    if ((u.stamina || 0) <= 10) return t('体力不足 · 暂停行动休息','Exhausted · Pause to rest');
    if ((u.weight || 0) >= (u.capacity || 20)) return t('背包已满 · 存放物资','Bag full · Store goods');
  };
  function remedy() {
    const u = me();
    if ((u?.water || 0) <= 25) s.command('drink');
    else if ((u?.satiety || 0) <= 25) s.command(u?.inventory?.apple ? 'eat' : 'gather apple;eat');
    else props.open();
  }
  const next = () => nextStep(s);
  return <div class="status-block">
    <button class="glass status" onClick={props.open} data-testid="status" data-x={me()?.grid_x} data-y={me()?.grid_y}>
      <div class="identity row">
        <Face species={animal(me()?.model || '')}/>
        <strong class="grow ellipsis">{s.guest() ? t('旅行者','Traveler') : me()?.name}</strong>
        <span class="row"><Icon name="bag" size={16}/>{me()?.weight}/{me()?.capacity}</span>
      </div>
      <div class="stats">
        <For each={stats}>{([key,icon,zh,en]) =>
          <span class={'vital ' + icon} data-testid={key} title={t(zh,en)} classList={{danger:(me()?.[key] || 0) <= 25}}>
            <Icon name={icon} size={17}/>
            <span><small>{t(zh,en)}</small><i><b style={{width:(me()?.[key] || 0) + '%'}}/></i></span>
            <strong>{me()?.[key]}</strong>
          </span>
        }</For>
      </div>
    </button>
    <Show when={warning()}><button class="warning glass" onClick={remedy}><Icon name="alert" size={17}/>{warning()}</button></Show>
    <Show when={hints() && next()}>{step =>
      <button class="glass objective" onClick={props.guide} data-testid="objective">
        <Icon name="flag" size={19}/>
        <span class="grow"><small>{t('第一座营地','First camp')} · {progressCount(s)}/{steps.length}</small>
          {t(step()[1],step()[2])}{step()[0] === 'gather_apple' ? ' · ' + (me()?.apples || 0) + '/3' : ''}
        </span>
        <Icon name="next" size={16}/>
      </button>
    }</Show>
  </div>;
}

export function Time(props:{session:Session}) {
  const s = props.session;
  const time = createMemo(() => clock(s.state()?.tick || 0));
  return <div class="clock">
    <div class="glass row date">
      <Icon name={time().night ? 'moon' : 'sun'} size={19}/>
      <span>{t('第 ','Day ')}{time().day}{t(' 天','')}</span><strong>{time().stamp}</strong>
    </div>
    <Show when={s.practice()}>
      <button data-testid="freeze" class="glass practice" onClick={s.freeze}>
        <Icon name={s.frozen() ? 'play' : 'pause'} size={15}/>
        {s.frozen() ? t('继续练习','Resume practice') : t('暂停练习','Pause practice')}
      </button>
    </Show>
  </div>;
}

const terrain = {grass:'#8da95c', forest:'#58804e', rock:'#b1ae8d', water:'#5faab9'};
const colors: Record<string,string> = {
  tree:'#275537',wood:'#715332',apple:'#ef5440',stone:'#e4dfc9',fiber:'#c2e271',wolf:'#8c152e',
  player:'#fffbe5',campfire:'#ffb940',chest:'#fcc47a',shelter:'#ffc065',workbench:'#ffcf6b',farm:'#632f19'
};
export function Minimap(props:{session:Session; center:()=>void; settings:()=>void}) {
  let map!:HTMLCanvasElement;
  const s = props.session;
  // The map has the same local view as the scene. No unrevealed terrain.
  createEffect(() => {
    const ctx = map.getContext('2d');
    const u = s.me();
    const state = s.state();
    if (!ctx || !u || !state) return;
    const k = 8;
    const x = (v:number) => (v - u.grid_x + 12) * k;
    const y = (v:number) => (v - u.grid_y + 12) * k;
    ctx.clearRect(0,0,200,200);
    for (const tile of state.tiles) {
      ctx.fillStyle = terrain[tile.kind];
      ctx.fillRect(x(tile.grid_x),y(tile.grid_y),k,k);
    }
    for (const other of state.units) {
      ctx.fillStyle = colors[other.kind] || '#fff9da';
      ctx.beginPath();
      ctx.arc(x(other.grid_x)+4,y(other.grid_y)+4,other.kind === 'tree' ? 4 : 3,0,2*Math.PI);
      ctx.fill();
    }
    ctx.fillStyle = '#fcf8e3';
    for (const p of u.path || []) ctx.fillRect(x(p.x)+2,y(p.y)+2,4,4);
    ctx.fillStyle = '#ffc54b';
    ctx.beginPath();
    ctx.arc(100,100,7,0,2*Math.PI);
    ctx.fill();
    ctx.strokeStyle = '#20342a';
    ctx.lineWidth = 3;
    ctx.stroke();
  });
  const center = () => t('镜头回中 · 空格','Recenter · Space');
  const settings = () => t('设置','Settings');
  return <div class="map-stack row">
    <div class="stack">
      <button class="glass round" aria-label={settings()} title={settings()} onClick={props.settings} data-testid="settings">
        <Icon name="settings"/>
      </button>
      <button class="glass round" aria-label={center()} title={center()} onClick={props.center} data-testid="center">
        <Icon name="target"/>
      </button>
    </div>
    <button class="map glass" onClick={props.center} title={center()}>
      <canvas ref={map} width="200" height="200" aria-label={t('小地图','Minimap')}/>
      <span>N</span>
      <small>{s.me()?.grid_x}, {s.me()?.grid_y}</small>
    </button>
  </div>;
}

export function Activity(props:{session:Session; queue:()=>void}) {
  const s = props.session;
  const me = s.me;
  const queue = () => me()?.action_queue || [];
  const paused = () => me()?.paused;
  const auto = () => me()?.auto;
  const active = () => !!queue().length || auto() !== 'off' || paused();
  return <>
    <Show when={s.flash()}>{entry =>
      <button class="flash glass" aria-live="polite" data-testid="feedback" classList={{short:!entry().ok}} onClick={props.queue}>
        <Icon name={entry().ok ? 'check' : 'alert'} size={17}/>{feedback(entry())}
      </button>
    }</Show>
    <Show when={active()}>
      <div class="activity row glass">
        <button class="plain grow" onClick={props.queue}>
          <Icon name={auto() === 'off' ? 'queue' : 'auto'} size={16}/>
          <span class="ellipsis">
            {paused() ? t('已暂停 · ','Paused · ') : ''}
            {queue().length ? actionName(queue()[0]!) : t('自动 · ','Auto · ') + label(auto() || '')}
          </span>
          <Show when={me()?.remaining}>{ticks => <small>~{(ticks() / 10).toFixed(1)}s</small>}</Show>
          <Show when={queue().length > 1}><small>+{queue().length - 1}</small></Show>
        </button>
        <button class="plain" aria-label={label(paused() ? 'resume' : 'pause')} onClick={() => s.command(paused() ? 'resume' : 'pause')}>
          <Icon name={paused() ? 'play' : 'pause'} size={16}/>
        </button>
        <button class="plain" aria-label={label('cancel')} onClick={() => s.command('cancel')}><Icon name="cancel" size={14}/></button>
        <progress value={me()?.progress || 0} max="1"/>
      </div>
    </Show>
  </>;
}

const actions:Record<string, [string,string]> = {
  tree:['砍伐','Chop'], stone:['开采','Mine'], wood:['拾取','Collect'], apple:['采摘','Pick'], fiber:['采集','Gather'],
  wolf:['攻击','Attack'], campfire:['休息','Rest'], shelter:['休息','Rest'], farm:['收获','Harvest'],
  workbench:['休息','Rest'], chest:['存放物资','Store goods'], drop:['拾取','Pick up']
};
export function Selection(props:{unit:Unit; close:()=>void; act:(command:string,append:boolean)=>void}) {
  const [confirm,setConfirm] = createSignal(false);
  const u = () => props.unit;
  createEffect(on(createMemo(() => u().id), () => setConfirm(false)));
  const action = () => actions[u().kind];
  const target = () => u().grid_x + ' ' + u().grid_y;
  const restricted = () => !u().owned && ['chest','farm'].includes(u().kind);
  const building = () => recipes.find(r => r.id === u().kind);
  const nonempty = () => Object.keys(u().inventory || {}).length > 0;
  return <div class="stack selection glass">
    <div class="row">
      <Icon name={u().kind} size={22}/>
      <strong class="grow ellipsis">{u().kind === 'player' ? u().name : label(u().kind)}</strong>
      <small>{u().grid_x}, {u().grid_y}</small>
      <button class="plain" aria-label={t('关闭','Close')} onClick={props.close}><Icon name="close" size={16}/></button>
    </div>
    <Show when={u().kind === 'wolf' || u().kind === 'player'}>
      <div class="row"><Icon name="heart" size={16}/> {u().hp} · {u().kind === 'wolf' ? t('有攻击性，建议装备木矛','Hostile. Equip a spear.') : label(animal(u().model))}</div>
    </Show>
    <Show when={u().kind === 'player'}>
      <p class="muted">{t('主动攻击其他玩家会失去新手保护。','Attacking a player ends your spawn protection.')}</p>
      <button class="small short" onClick={e => confirm() ? props.act('attack ' + target(),e.shiftKey) : setConfirm(true)}>
        {confirm() ? t('确认攻击','Confirm attack') : t('攻击玩家','Attack player')}
      </button>
    </Show>
    <Show when={building()}>{r => <p class="muted">{t(...r().purpose)}</p>}</Show>
    <Show when={nonempty()}>
      <p>{Object.entries(u().inventory!).map(([name,n]) => label(name) + ' ×' + n).join(' · ')}</p>
    </Show>
    <Show when={u().needed}>{remaining =>
      <>
        <p>{t('共建中 · 还需要 ','Shared build · Still needed ')}
          {Object.entries(remaining()).map(([name,n]) => label(name) + ' ×' + n).join(' · ')}
        </p>
        <button class="primary" data-testid="contribute" onClick={e => props.act('contribute ' + target(),e.shiftKey)}>
          {label('contribute')}
        </button>
      </>
    }</Show>
    <Show when={!u().needed && action()}>{a =>
      <button class="primary" data-testid="interact" disabled={restricted()}
        onClick={e => props.act('interact ' + target(),e.shiftKey)}>
        {restricted() ? t('仅所有者可用','Owner only') : t(...a())}
      </button>
    }</Show>
    <Show when={u().owned && building()}>
      <button class="small" disabled={nonempty()} onClick={e => confirm() ? props.act('dismantle ' + target(),e.shiftKey) : setConfirm(true)}>
        {nonempty() ? t('拆除前请清空','Empty before dismantling') :
          confirm() ? (u().needed ? t('确认拆除 · 材料不返还','Confirm · No refund') :
            t('确认拆除 · 回收部分材料','Confirm · Recover some materials')) : label('dismantle')}
      </button>
    </Show>
  </div>;
}

const commands = [
  'gather apple 3','gather wood','gather stone','gather fiber','eat apple','drink','craft axe','craft spear',
  ...recipes.filter(r => r.building).map(r => 'build ' + r.id),
  'plan shelter','plan workbench','equip axe','equip spear','store','take apple','home','auto survive','auto wood','auto apple','auto off',
  'move north','move east','move south','move west','cancel','pause','resume','query_state','query_world'
];
export function CommandBar(props:{session:Session; history:string[]; close:()=>void}) {
  let input!:HTMLInputElement;
  const [value,setValue] = createSignal('');
  let at = -1;
  let draft = '';
  const tail = () => value().split(';').pop()!.trim().toLowerCase();
  const options = () => commands.filter(cmd => cmd.startsWith(tail()) && cmd !== tail()).slice(0,4);
  function complete(example:string) {
    setValue(value().slice(0,value().lastIndexOf(';') + 1) + example);
    input.focus();
  }
  function submit() {
    const command = value().trim();
    if (command && props.session.command(command)) {
      if (props.history[0] !== command) props.history.unshift(command);
      if (props.history.length > 50) props.history.pop();
      props.close();
    }
  }
  function key(e:KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'Escape') props.close();
    else if (e.key === 'Tab' && options()[0]) complete(options()[0]!);
    else if (e.key === 'Enter') submit();
    else if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      if (at === -1) draft = value();
      at = Math.max(-1, Math.min(props.history.length - 1,at + (e.key === 'ArrowUp' ? 1 : -1)));
      setValue(at < 0 ? draft : props.history[at]!);
    } else return;
    e.preventDefault();
    e.stopPropagation();
  }
  onMount(() => input.focus());
  return <div class="command glass stack">
    <div class="suggestions">
      <For each={options()}>{cmd =>
        <button class="small" onClick={() => complete(cmd)} title={actionName(cmd)}>{cmd}</button>
      }</For>
    </div>
    <div class="row">
      <Icon name="command"/>
      <input ref={input} data-testid="command" autocomplete="off" autocapitalize="off" spellcheck={false}
        value={value()} onInput={e => {setValue(e.currentTarget.value); at = -1;}} onKeyDown={key}
        placeholder={t('输入指令，如 gather apple; eat','Try gather apple; eat')}/>
      <button class="primary" aria-label={t('提交','Submit')} onClick={submit}><Icon name="go" size={16}/></button>
      <button class="plain" aria-label={t('关闭','Close')} onClick={props.close}><Icon name="close" size={17}/></button>
    </div>
  </div>;
}
