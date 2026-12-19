import { createEffect, createMemo, createSignal, ErrorBoundary, For, onCleanup, onMount, Show } from 'solid-js';
import BabylonScene from './game/BabylonScene';
import { createSession } from './network/WebSocketClient';
import type { Unit } from './network/types';
import { animals, hints, label, language, low, sound, t, tabs, type Panel } from './ui/catalog';
import { Activity, CommandBar, Minimap, Selection, Status, Time } from './ui/Hud';
import { Icon } from './ui/Icon';
import { Menu } from './ui/Menu';
import { Panels } from './ui/Panels';
import './ui/styles.css';

export default function App() {
  const session = createSession();
  const [species, setSpecies] = createSignal(animals[0]!);
  const [panel, setPanel] = createSignal<Panel>();
  const [consoleOpen, setConsoleOpen] = createSignal(false);
  const [selection, setSelection] = createSignal('');
  const [placement, setPlacement] = createSignal('');
  const [focus, setFocus] = createSignal(0);
  const [badSite, setBadSite] = createSignal(false);
  const selected = createMemo(() => session.state()?.units.find(unit => unit.id === selection()));
  const history:string[] = [];
  const playing = () => session.phase() === 'playing';
  const center = () => setFocus(value => value + 1);
  const jobs = () => session.me()?.action_queue?.length || 0;
  const close = () => {
    setPanel(undefined);
    setConsoleOpen(false);
    setSelection('');
    setPlacement('');
    setBadSite(false);
  };
  function toggle(which:Panel) {
    const open = panel() === which;
    close();
    if (!open) setPanel(which);
  }
  function commandLine() {
    const open = consoleOpen();
    close();
    setConsoleOpen(!open);
  }
  function place(kind:string) {
    close();
    setPlacement(kind);
  }
  function act(command:string,append:boolean) {
    // A normal map click replaces queued orders. Shift requests an append.
    // The server interrupts automatic jobs itself and resumes them when idle.
    const auto = session.me()?.auto !== 'off';
    if (!append && jobs() && !session.me()?.automatic) {
      // Removing manual orders preserves a collection quota and its delivery.
      if (auto) session.command(Array<string>(jobs()).fill('remove 0').join(';'));
      else session.command('cancel');
    }
    session.command(command);
    close();
  }
  function pick(x:number,y:number,unit:Unit|undefined,button:number,shift:boolean) {
    if (!playing()) return;
    const tile = session.state()?.tiles.find(tile => tile.grid_x === x && tile.grid_y === y);
    if (!tile) return;
    const coords = x + ' ' + y;
    if (placement()) {
      if (unit || tile.kind === 'water') {
        setBadSite(true);
        return;
      }
      act('build ' + placement() + ' ' + coords,shift);
    } else if (unit?.id === session.id()) {
      toggle('inventory');
    } else if (unit && (button === 0 || unit.kind === 'player' || !!unit.needed)) {
      close();
      setSelection(unit.id);
    } else {
      act((unit || tile.kind === 'water' ? 'interact ' : 'goto ') + coords,shift);
    }
  }
  let keyboardNavigation = false;
  function pointer() { keyboardNavigation = false; }
  function key(e:KeyboardEvent) {
    if (e.key === 'Tab') keyboardNavigation = true;
    if (!playing() || e.isComposing || e.repeat || e.altKey || e.ctrlKey || e.metaKey || e.defaultPrevented) return;
    if (e.target instanceof HTMLInputElement) {
      if (e.key === 'Escape') close();
      return;
    }
    if (keyboardNavigation && e.target instanceof HTMLButtonElement && ['Enter',' '].includes(e.key)) return;
    const tab = tabs.find((row,index) => e.key.toUpperCase() === row[4] || e.key === String(index + 1));
    if (tab) toggle(tab[0]);
    else if (e.key === 'Enter') commandLine();
    else if (e.key === ' ') center();
    else if (e.key === 'Escape') {
      if (panel() || consoleOpen() || selected() || placement()) close();
      else if (jobs() || session.me()?.auto !== 'off') session.command('cancel');
      else toggle('settings');
    } else return;
    e.preventDefault();
  }
  onMount(() => {
    window.addEventListener('keydown',key);
    window.addEventListener('pointerdown',pointer);
  });
  onCleanup(() => {
    window.removeEventListener('keydown',key);
    window.removeEventListener('pointerdown',pointer);
  });
  createEffect(() => {
    document.documentElement.lang = language() === 'zh' ? 'zh-CN' : 'en';
    localStorage.setItem('pc.low', String(low()));
    localStorage.setItem('pc.sound', String(sound()));
    localStorage.setItem('pc.hints', String(hints()));
  });
  createEffect(() => {
    if (!playing()) close();
    if (!session.id()) history.length = 0;
    else if (playing() && session.practice()) setPanel('guide');
  });
  return <div class="game" classList={{'low-detail':low()}}>
    <ErrorBoundary fallback={<div class="webgl-error">{t('图形加载失败，请检查浏览器的 WebGL 支持。','Unable to load graphics. Check WebGL support.')}</div>}>
      <BabylonScene state={session.phase() === 'creating' ? null : session.state()}
        preview={session.phase() === 'creating' ? species() : undefined} myId={session.id()} focus={focus()} language={language()} low={low()}
        enableSound={sound()} selected={selected()?.id} placement={placement()} onPick={pick}/>
    </ErrorBoundary>
    <Show when={playing()} fallback={<Menu session={session} species={species()} choose={setSpecies}/>}>
      <div class="hud" classList={{'with-panel':!!panel()}}>
        <Status session={session} open={() => toggle('inventory')} guide={() => toggle('guide')}/>
        <Time session={session}/>
        <Minimap session={session} center={center} settings={() => toggle('settings')}/>
        <Show when={panel()} keyed>{tab =>
          <Panels session={session} panel={tab} open={toggle} close={close} place={place}/>
        }</Show>
        <div class="dock">
          <Show when={selected()}>{unit =>
            <Selection unit={unit()} close={close} act={act}/>
          }</Show>
          <Show when={placement()}>
            <div class="glass row site" classList={{short:badSite()}}>
              <Icon name={placement()}/>{label(placement())} · {badSite() ? t('不可用，请另选空地','Blocked. Pick open ground.') : t('点击空地建造','Click open ground to build')}
              <button class="plain" onClick={close} aria-label={t('取消','Cancel')}><Icon name="close" size={17}/></button>
            </div>
          </Show>
          <Activity session={session} queue={() => toggle('queue')}/>
          <Show when={consoleOpen()}><CommandBar session={session} history={history} close={close}/></Show>
          <nav class="glass toolbar" aria-label={t('快捷栏','Toolbar')}>
            <For each={tabs}>{([id,icon,zh,en,key]) =>
              <button data-testid={id} title={t(zh,en) + ' · ' + key} aria-pressed={panel() === id} onClick={() => toggle(id)}>
                <Icon name={icon} size={23}/><span>{t(zh,en)}</span><kbd>{key}</kbd>
                <Show when={id === 'auto' && session.me()?.auto !== 'off'}><b class="active-dot"/></Show>
                <Show when={id === 'queue' && jobs()}><b class="badge">{jobs()}</b></Show>
              </button>
            }</For>
            <button data-testid="command-toggle" aria-pressed={consoleOpen()} title={t('命令 · Enter','Command · Enter')} onClick={commandLine}>
              <Icon name="command" size={23}/><span>{t('命令','Console')}</span><kbd>↵</kbd>
            </button>
          </nav>
        </div>
      </div>
    </Show>
  </div>;
}
