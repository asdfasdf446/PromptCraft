import { createMemo, createSignal, For, Match, Show, Switch } from 'solid-js';
import type { LogEntry, Session } from '../network/WebSocketClient';
import type { Unit } from '../network/types';
import {
  actionName, clock, hints, label, low, recipes, resourceNames, setHints, setLow, setSound, sound,
  steps, t, tabs, type Panel
} from './catalog';
import { Icon } from './Icon';
import { Locale } from './Menu';

interface PanelProps {
  session:Session;
  panel:Panel;
  close:()=>void;
  open:(panel:Panel)=>void;
  place:(kind:string)=>void;
}

const items = [...resourceNames,'axe','spear'];
const count = (s:Session,item:string) => s.me()?.inventory?.[item] || 0;

function Inventory(props:PanelProps) {
  const s = props.session;
  const [item, select] = createSignal('apple');
  const [amount,setAmount] = createSignal(1);
  const equipment = () => s.me()?.equipment;
  const available = () => count(s,item());
  const resource = () => resourceNames.includes(item());
  const chest = () => s.state()?.units.filter(u => u.kind === 'chest' && u.owned)
    .sort((a,b) => distance(s.me()!,a) - distance(s.me()!,b))[0];
  function distance(a:Unit,b:Unit) {
    return Math.max(Math.abs(a.grid_x - b.grid_x), Math.abs(a.grid_y - b.grid_y));
  }
  return <>
    <div class="row spread">
      <span>{t('负重','Load')} <strong>{s.me()?.weight} / {s.me()?.capacity}</strong></span>
      <span class="row"><Icon name={equipment() || 'player'}/>{equipment() ? label(equipment()!) : t('徒手','Bare hands')}</span>
    </div>
    <progress value={s.me()?.weight || 0} max={s.me()?.capacity || 20}/>
    <div class="item-grid">
      <For each={items}>{name => <button onClick={() => select(name)} aria-pressed={item() === name} data-testid={'item-' + name}>
        <Icon name={name} size={26} class={name}/>
        <span>{label(name)}</span>
        <strong>{count(s,name)}</strong>
      </button>}</For>
    </div>
    <div class="stack inset">
      <div class="row spread">
        <strong>{label(item())}</strong>
        <Show when={available() > 0}>
          <button class="small" onClick={() => s.command('drop ' + item())}>{t('放下一个','Drop one')}</button>
        </Show>
      </div>
      <Show when={resource()} fallback={
        <button disabled={!available() || equipment() === item()} onClick={() => s.command('equip ' + item())}>
          {equipment() === item() ? label('equipped') : label('equip')}
        </button>
      }>
        <Show when={item() === 'apple' && available()}>
          <button class="primary" onClick={() => s.command('eat apple')}>{t('进食 · 饱食 +35','Eat · Food +35')}</button>
        </Show>
        <div class="row">
          <button class="grow" onClick={() => s.command('gather ' + item() + ' ' + amount())}>
            <Icon name="fiber" size={17}/>{label('gather')} × {amount()}
          </button>
          <Counter amount={amount()} change={setAmount} max={20}/>
        </div>
      </Show>
    </div>
    <h3>{t('营地','Camp')}</h3>
    <div class="pair">
      <button onClick={() => s.command('home')} disabled={!s.me()?.home}><Icon name="shelter"/>{label('home')}</button>
      <button onClick={() => s.command('store')}><Icon name="chest"/>{t('存放物资','Store goods')}</button>
    </div>
    <Show when={chest()} fallback={<p class="muted">{t('附近没有自己的储物箱。在工坊建造一个，存放木材、石头、纤维和苹果。','No chest in sight. Build one to store wood, stone, fiber and apples.')}</p>}>
      {container => <>
        <p class="muted">{t('附近的储物箱','Nearby chest')} · {container().grid_x}, {container().grid_y}</p>
        <div class="pair">
          <For each={items.filter(name => container().inventory?.[name])}>{name =>
            <button class="small" onClick={() => s.command('take ' + name)}>
              <Icon name={name}/>{label(name)} ×{container().inventory?.[name]} · {label('take')} 1
            </button>
          }</For>
        </div>
      </>}
    </Show>
  </>;
}

function Counter(props:{amount:number; change:(amount:number)=>void; max:number}) {
  return <div class="row counter">
    <button disabled={props.amount <= 1} onClick={() => props.change(props.amount - 1)}>−</button>
    <button disabled={props.amount >= props.max} onClick={() => props.change(props.amount + 1)}>+</button>
  </div>;
}

function missing(s:Session, cost:Record<string,number>, amount = 1) {
  return Object.entries(cost).map(([name,n]) => ({name,need:n * amount - count(s,name)})).filter(m => m.need > 0);
}

function Craft(props:PanelProps) {
  const s = props.session;
  const [selected, select] = createSignal(recipes[0]!);
  const [amount, setAmount] = createSignal(1);
  const shortages = () => missing(s, selected().cost, amount());
  const id = () => selected().id;
  const building = () => selected().building;
  const canPlan = () => ['shelter','workbench'].includes(id()) &&
    Object.keys(selected().cost).some(item => count(s,item) > 0);
  const verb = () => building() ? 'build' : 'craft';
  function make() {
    const command = verb() + ' ' + id();
    s.command(Array<string>(amount()).fill(command).join(';'));
  }
  return <>
    <p class="muted">{t('选择配方查看用途。靠近工作台可以加快制作。','Select a recipe. A nearby workbench speeds up crafting.')}</p>
    <div class="recipe-grid">
      <For each={recipes}>{r =>
        <button data-testid={'recipe-' + r.id} aria-pressed={id() === r.id} onClick={() => {select(r); setAmount(1);}}>
          <Icon name={r.id} size={25}/><span>{label(r.id)}</span>
          <Show when={!missing(s,r.cost).length}><Icon name="check" class="ready" size={15}/></Show>
        </button>
      }</For>
    </div>
    <div class="inset stack">
      <div class="row spread">
        <h3>{label(id())} × {amount()}</h3>
        <Show when={!building()}><Counter amount={amount()} change={setAmount} max={10}/></Show>
      </div>
      <p class="muted">{t(...selected().purpose)}</p>
      <div class="costs">
        <For each={Object.entries(selected().cost)}>{([name,n]) =>
          <span class="row" classList={{short:count(s,name) < n * amount()}}>
            <Icon name={name} size={16}/>{label(name)} {count(s,name)}/{n * amount()}
          </span>
        }</For>
      </div>
      <Show when={shortages().length}>
        <button onClick={() => s.command(shortages().map(m => 'gather ' + m.name + ' ' + m.need).join(';'))}>
          <Icon name="fiber" size={16}/>{t('采集所缺材料','Gather missing materials')}
        </button>
      </Show>
      <button class="primary" data-testid={verb() + '-' + id()} disabled={shortages().length > 0} onClick={make}>
        <Icon name={id()}/>{building() ? t('在身边建造','Build nearby') : label('craft')} · {label(id())}
      </button>
      <Show when={building() && canPlan() && shortages().length}>
        <button data-testid={'plan-' + id()} onClick={() => s.command('plan ' + id())}>
          {t('用现有材料在身边发起共建','Start shared build with available materials')}
        </button>
      </Show>
      <Show when={building()}>
        <button disabled={shortages().length > 0} data-testid="place" onClick={() => props.place(id())}>
          <Icon name="target"/>{t('选择位置','Pick a site')}
        </button>
      </Show>
    </div>
    <button class="ghost" onClick={() => props.open('queue')}>
      <Icon name="queue"/>{t('查看行动队列','View task queue')} · {s.me()?.action_queue?.length || 0}
    </button>
  </>;
}

const modes = [
  ['off','手动','Manual','只执行你安排的行动','Only do what you request.'],
  ['survive','维持生存','Survival','饥饿时寻找苹果，口渴时饮水','Find apples when hungry. Drink when thirsty.'],
  ['wood','收集木材','Collect wood','兼顾生存，寻找木材并归仓','Meet needs, gather wood and store it.'],
  ['apple','收集苹果','Collect apples','兼顾生存，寻找苹果并归仓','Meet needs, gather apples and store them.']
] as const;

function Auto(props:PanelProps) {
  const s = props.session;
  const [quota, setQuota] = createSignal('');
  const production = (mode:string) => mode === 'apple' || mode === 'wood';
  const valid = () => !quota() || (Number.isInteger(Number(quota())) && +quota() >= 1 && +quota() <= 100);
  const activate = (mode:string) => s.command('auto ' + mode + (production(mode) && quota() ? ' ' + Number(quota()) : ''));
  return <>
    <div class="inset stack">
      <label class="row spread">{t('本次采集量','Gathering target')}
        <input class="quota" data-testid="quota" type="number" min="1" max="100" step="1" placeholder={t('不限','Unlimited')}
          value={quota()} onInput={e => setQuota(e.currentTarget.value)}/>
      </label>
      <small classList={{short:!valid()}}>{t('输入 1～100 或留空，再选择木材或苹果。','Enter 1–100 or leave blank, then choose wood or apples.')}</small>
      <Show when={s.me()?.quota != null}>
        <strong data-testid="quota-left">{label(s.me()?.auto || '')} · {s.me()?.quota ? t('还需采集 ','Remaining ') + s.me()?.quota : t('正在归仓','Delivering')}</strong>
      </Show>
    </div>
    <p class="muted">{t('手动指令优先。切换策略后，角色会在空闲时自行行动。','Your commands come first. The selected strategy runs while idle.')}</p>
    <For each={modes}>{([id,zh,en,sub,enSub]) =>
      <button class="strategy" data-testid={'auto-' + id} aria-pressed={s.me()?.auto === id}
        disabled={production(id) && !valid()} onClick={() => activate(id)}>
        <Icon size={24} name={id === 'off' ? 'player' : id === 'survive' ? 'heart' : id}/>
        <span class="grow"><strong>{t(zh,en)}</strong><small>{t(sub,enSub)}</small></span>
        <Show when={s.me()?.auto === id}><Icon name="check"/></Show>
      </button>
    }</For>
    <p class="muted">{t('角色会躲避身边的狼。有营地时，无限采集会在 20:00 归营，次日 06:00 恢复。定量采集完成后转为手动。','Avoid wolves. Unlimited gathering pauses at camp from 20:00 to 06:00. A fixed amount returns to manual mode on completion.')}</p>
    <p class="muted">{t('建造自己的储物箱来接收物资。背包满了、附近缺少资源或路径受阻时，采集可能暂停。','Build your own chest for deliveries. Gathering may stop if the bag is full, resources run out or the path is blocked.')}</p>
    <div class="pair">
      <button onClick={() => props.open('craft')}><Icon name="craft"/>{t('工坊','Craft')}</button>
      <button onClick={() => props.open('queue')}><Icon name="queue"/>{t('查看进度','Progress')}</button>
    </div>
  </>;
}

export function feedback(e:LogEntry) {
  if (e.character) {
    const u = e.character;
    return [u.grid_x + ', ' + u.grid_y, 'HP ' + u.hp, t('饱食 ','Food ') + u.satiety, t('水分 ','Water ') + u.water,
      t('体力 ','Stamina ') + u.stamina, t('负重 ','Load ') + u.weight + '/' + u.capacity].join(' · ');
  }
  if (e.region) return t('可见地块 ','Visible tiles ') + e.region.tiles + t(' · 对象 ',' · Objects ') + e.region.units;
  const verb = e.verb && actionName(e.verb);
  if (e.message === 'auto' && e.verb !== 'auto') return verb;
  if (e.message === 'gathered' && e.verb.startsWith('gather ')) return label('gathered') + ' · ' + actionName(e.verb.slice(7));
  return [verb, label(e.message),e.text].filter(Boolean).join(' · ');
}

function Queue(props:PanelProps) {
  const s = props.session;
  const jobs = () => s.me()?.action_queue || [];
  const paused = () => s.me()?.paused;
  return <>
    <div class="row spread">
      <strong>{jobs().length} / 10</strong>
      <div class="row">
        <button class="small" data-testid="pause" onClick={() => s.command(paused() ? 'resume' : 'pause')}>
          <Icon name={paused() ? 'play' : 'pause'} size={15}/>{label(paused() ? 'resume' : 'pause')}
        </button>
        <button class="small" data-testid="cancel" onClick={() => s.command('cancel')}>{t('清空并停止自动','Clear & stop auto')}</button>
      </div>
    </div>
    <Show when={jobs().length} fallback={<p class="muted">{t('当前没有行动。右键点击目标或按 Enter 输入指令。','No tasks. Right-click a target or press Enter to type a command.')}</p>}>
      <progress value={s.me()?.progress || 0} max="1"/>
      <Show when={s.me()?.remaining}>{ticks => <small>{t('当前动作约剩 ','Current action · about ')}{(ticks() / 10).toFixed(1)} s</small>}</Show>
      <For each={jobs()}>{(job,index) =>
        <div class="row task">
          <small>{index() + 1}</small>
          <span class="grow">{actionName(job)}</span>
          <button class="plain" aria-label={label('remove')} onClick={() => s.command('remove ' + index())}><Icon name="close" size={16}/></button>
        </div>
      }</For>
    </Show>
    <h3>{t('最近事件','Recent events')}</h3>
    <div data-testid="log" class="log">
      <For each={s.log()} fallback={<p class="muted">{t('事件记录将在这里显示。','Events will appear here.')}</p>}>{entry =>
        <p classList={{short:!entry.ok}}>
          <time>{clock(entry.tick).stamp}</time>{feedback(entry)}
        </p>
      }</For>
    </div>
  </>;
}

export function nextStep(s:Session) {
  return steps.find(([key]) => !s.me()?.completed?.includes(key));
}
export function progressCount(s:Session) {
  return steps.filter(([key]) => s.me()?.completed?.includes(key)).length;
}

function Guide(props:PanelProps) {
  const s = props.session;
  const next = createMemo(() => nextStep(s));
  const busy = () => !!s.me()?.action_queue?.length;
  const instruction = () => {
    const step = next();
    if (!step) return '';
    if (step[0] === 'move') {
      const u = s.me()!;
      const dirs = [[0,-1,'north'],[1,0,'east'],[0,1,'south'],[-1,0,'west']] as const;
      for (const [dx,dy,dir] of dirs) {
        const match = (p:{grid_x:number;grid_y:number}) => p.grid_x === u.grid_x + dx && p.grid_y === u.grid_y + dy;
        const tile = s.state()?.tiles.find(match);
        if (tile && tile.kind !== 'water' && !s.state()?.units.some(match)) return 'move ' + dir;
      }
    }
    if (step[0] === 'auto_store' && clock(s.state()?.tick || 0).night) return 'auto wood 3';
    if (step[0] === 'gather_apple') return 'gather apple ' + Math.max(1,3 - (s.me()?.apples || 0));
    if (step[0] === 'eat' && !count(s,'apple')) return 'gather apple;eat apple';
    const recipe = recipes.find(r => r.id === step[3].split(' ')[1]);
    const gather = recipe ? missing(s,recipe.cost).map(m => 'gather ' + m.name + ' ' + m.need) : [];
    return [...gather,step[3]].join(';');
  };
  return <>
    <Show when={s.practice()}>
      <div class="pair">
        <button data-testid="practice-pause" onClick={s.freeze}>{s.frozen() ? t('继续练习','Resume practice') : t('暂停练习','Pause practice')}</button>
        <button data-testid="practice-reset" onClick={s.restart}>{t('从头练习','Restart practice')}</button>
      </div>
    </Show>
    <div class="inset stack">
      <div class="row spread"><strong>{t('第一座营地','First camp')}</strong>{progressCount(s)}/{steps.length}</div>
      <progress value={progressCount(s)} max={steps.length}/>
      <Show when={next()} fallback={<p>{t('营地落成！在自动面板更换采集策略，或继续探索荒野。','Camp complete! Try another strategy or explore the wild.')}</p>}>
        {step => <>
          <h3>{t(step()[1],step()[2])}</h3>
          <code>{instruction()}</code>
          <Show when={step()[0] === 'auto_store'}>
            <p class="muted">{t('自动采集会先满足生存需求。夜间改为定量采集，入库后恢复手动。','Survival needs come first. At night, a fixed order runs until delivery, then stops.')}</p>
          </Show>
          <button data-testid="guide-next" class="primary" disabled={s.frozen() || busy()} onClick={() => s.command(instruction())}>
            <Icon name="play" size={17}/>{busy() ? t('行动中…','Working…') : t('执行这一步','Run this step')}
          </button>
        </>}
      </Show>
      <button class="small ghost" onClick={() => setHints(!hints())}>{hints() ? t('隐藏目标提示','Hide hints') : t('显示目标提示','Show hints')}</button>
    </div>
    <h3>{t('操作','Controls')}</h3>
    <p class="muted">{t('左键查看目标，右键移动或直接互动。按住 Shift 追加行动。触屏点选目标后点击互动。','Inspect with left click. Right-click to move or interact. Hold Shift to queue. On touch, select then act.')}</p>
    <p class="muted">{t('WASD 平移，中键拖动镜头，滚轮缩放，空格回中。Esc 关闭面板或取消行动。','WASD pans. Middle drag rotates. Scroll to zoom, Space to recenter. Esc closes a panel or cancels tasks.')}</p>
    <p class="muted">{t('按 Enter 输入指令，英文分号分隔。用 ↑ ↓ 查看历史，Tab 补全。','Enter opens commands. Separate with semicolons. ↑ ↓ for history, Tab to complete.')}</p>
    <h3>{t('挑战清单','Milestones')}</h3>
    <For each={steps}>{([key,zh,en]) =>
      <div class="row milestone" classList={{done:s.me()?.completed?.includes(key)}}>
        <Icon name={s.me()?.completed?.includes(key) ? 'check' : 'flag'} size={16}/>{t(zh,en)}
        <Show when={key === 'gather_apple'}> · {s.me()?.apples || 0}/3</Show>
      </div>
    }</For>
  </>;
}

function Settings(props:PanelProps) {
  const s = props.session;
  return <>
    <div class="row spread">{t('语言','Language')}<Locale/></div>
    <div class="row spread">{t('画质','Graphics')}
      <button onClick={() => setLow(!low())} data-testid="quality">{low() ? t('流畅','Low') : t('标准','Standard')}</button>
    </div>
    <div class="row spread">{t('音效','Sound')}
      <button onClick={() => setSound(!sound())}>{sound() ? t('开启','On') : t('关闭','Off')}</button>
    </div>
    <div class="row spread">{t('目标提示','Hints')}
      <button onClick={() => setHints(!hints())}>{hints() ? t('开启','On') : t('关闭','Off')}</button>
    </div>
    <p class="muted">{s.guest() ? t('离开后无法继续当前的临时旅程。','This temporary journey cannot be resumed after leaving.') :
      t('世界会继续运行，请在离开前选择合适的自动策略。','The world keeps running. Choose a strategy before leaving.')}</p>
    <button data-testid="logout" onClick={s.logout}><Icon name="exit"/>{t('退出到主菜单','Leave world')}</button>
  </>;
}

export function Panels(props:PanelProps) {
  const tab = () => tabs.find(([id]) => id === props.panel);
  return <aside class="glass panel" aria-label={tab() ? t(tab()![2],tab()![3]) : t('设置','Settings')}>
    <header class="row">
      <Icon name={tab()?.[1] || 'settings'}/>
      <h2 class="grow">{tab() ? t(tab()![2],tab()![3]) : t('设置','Settings')}</h2>
      <button class="plain" aria-label={t('关闭','Close')} onClick={props.close}><Icon name="close"/></button>
    </header>
    <div class="stack contents">
      <Switch>
        <Match when={props.panel === 'inventory'}><Inventory {...props}/></Match>
        <Match when={props.panel === 'craft'}><Craft {...props}/></Match>
        <Match when={props.panel === 'auto'}><Auto {...props}/></Match>
        <Match when={props.panel === 'queue'}><Queue {...props}/></Match>
        <Match when={props.panel === 'guide'}><Guide {...props}/></Match>
        <Match when={props.panel === 'settings'}><Settings {...props}/></Match>
      </Switch>
    </div>
    <Show when={props.session.flash() && props.panel !== 'queue'}>
      <p class="compact-result" role="status" classList={{short:!props.session.flash()?.ok}}>
        {props.session.flash() && feedback(props.session.flash()!)}
      </p>
    </Show>
  </aside>;
}
