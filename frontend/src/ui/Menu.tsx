import { createSignal, For, Match, Show, Switch } from 'solid-js';
import type { Session } from '../network/WebSocketClient';
import { animal, animals, label, switchLocale, t } from './catalog';
import { Crest, Icon } from './Icon';

export function Locale() {
  return <button class="row" onClick={switchLocale} data-testid="language">
    <Icon name="globe" size={17}/>{t('English', '中文')}
  </button>;
}

const faces:Record<string,string> = {
  bunny:'🐰', cat:'🐱', dog:'🐶', pig:'🐷', cow:'🐮', chick:'🐥', tiger:'🐯', lion:'🦁',
  elephant:'🐘', hog:'🐗', parrot:'🦜', fish:'🐟', monkey:'🐵', giraffe:'🦒', caterpillar:'🐛'
};

export function Face(props:{species:string}) {
  return <span class="face" aria-hidden="true">{faces[props.species] ?? '🌿'}</span>;
}

export function Menu(props:{session:Session; species:string; choose:(name:string)=>void}) {
  const s = props.session;
  const [mode,setMode] = createSignal<'login'|'register'>();
  const hasSave = () => s.error() !== 'auth_failed' && !!localStorage.getItem('userToken');
  const busy = () => s.pending();
  const login = () => mode() === 'login';
  function submit(e:SubmitEvent & {currentTarget:HTMLFormElement}) {
    e.preventDefault();
    const fields = new FormData(e.currentTarget);
    void s.enter(mode()!, String(fields.get('username')), String(fields.get('password')));
  }
  return <div class="welcome">
    <div class="locale"><Locale/></div>
    <main class="intro">
      <Crest/>
      <Switch>
        <Match when={s.phase() === 'menu' && !mode()}>
          <p class="tagline">{t('在林间醒来，亲手建起第一座营地。','Wake in the woods. Build a camp of your own.')}</p>
          <div class="stack menu-list">
            <Show when={hasSave()}>
              <button class="primary" data-testid="continue" disabled={busy()} onClick={() => s.enter('resume')}>
                <Icon name="play"/>{t('继续旅程','Continue')}
              </button>
            </Show>
            <button classList={{primary:!hasSave()}} data-testid="guest" disabled={busy()} onClick={() => s.enter('guest')}>
              <Icon name="guest"/>{t('游客进入世界','Play as guest')}<Icon name="go"/>
            </button>
            <div class="pair">
              <button data-testid="login" disabled={busy()} onClick={() => {s.clearError(); setMode('login');}}>
                <Icon name="player"/>{t('登录','Sign in')}
              </button>
              <button data-testid="register" disabled={busy()} onClick={() => {s.clearError(); setMode('register');}}>
                {t('注册账号','Register')}
              </button>
            </div>
            <button data-testid="practice" class="ghost" disabled={busy()} onClick={() => s.enter('practice')}>
              <Icon name="guide"/>{t('练习营地 · 单人教学','Practice camp · Solo tutorial')}
            </button>
          </div>
          <p class="muted">{busy() ? t('正在进入…','Joining…') : t('游客和练习进度仅临时保留。注册后可继续旅程。','Guest and practice sessions are temporary. Register to keep your progress.')}</p>
        </Match>
        <Match when={s.phase() === 'menu' && mode()}>
          <h2>{login() ? t('欢迎回来','Welcome back') : t('注册账号','Create account')}</h2>
          <form onSubmit={submit} class="stack menu-list">
            <label>{t('用户名','Username')}
              <input data-testid="username" name="username" autocomplete="username" required/>
            </label>
            <label>{t('密码','Password')}
              <input data-testid="password" name="password" type="password" autocomplete={login() ? 'current-password' : 'new-password'} required/>
            </label>
            <button type="submit" data-testid="submit-auth" disabled={busy()} class="primary">
              {busy() ? t('请稍候…','Please wait…') : login() ? t('登录','Sign in') : t('注册并进入','Register & join')}
              <Icon name="go"/>
            </button>
            <button type="button" class="ghost" disabled={busy()} onClick={() => {s.clearError(); setMode(undefined);}}>
              <Icon name="back"/>{t('返回','Back')}
            </button>
          </form>
        </Match>
        <Match when={s.phase() === 'creating'}>
          <h2>{t('选择你的角色','Choose your character')}</h2>
          <div class="animal-grid">
            <For each={animals}>{kind =>
              <button aria-pressed={kind === props.species} title={label(kind)} onClick={() => props.choose(kind)}>
                <Face species={kind}/><small>{label(kind)}</small>
              </button>
            }</For>
          </div>
          <div class="stack menu-list">
            <button disabled={busy()} data-testid="create-character" class="primary" onClick={() => s.create('animals/animal-' + props.species + '.glb')}>
              {t('开始旅程','Start journey')}<Icon name="go"/>
            </button>
            <button disabled={busy()} class="ghost" onClick={s.logout}>{t('返回主菜单','Back to menu')}</button>
          </div>
        </Match>
        <Match when={s.phase() === 'dead'}>
          <h2>{t('这段旅程结束了','Your journey has ended')}</h2>
          <div class="stack menu-list">
            <Show when={s.lastLife()}>{u =>
              <div class="row"><Face species={animal(u().model)}/>{label(u().name)} · {u().grid_x}, {u().grid_y}</div>
            }</Show>
            <p>{t('死因','Cause of death')} · {label(s.cause() || 'dead')}</p>
            <p class="muted">{t('留意饱食与水分，远离野狼。下一次试试在营火旁休息，或开启自动生存。','Watch food and water and avoid wolves. Rest at a campfire or enable survival mode.')}</p>
            <Show when={!s.practice()} fallback={<button class="primary" onClick={s.restart}>{t('重新练习','Retry practice')}</button>}>
              <button class="primary" data-testid="respawn" onClick={s.respawn}>{t('重新选择角色','Start a new life')}<Icon name="go"/></button>
            </Show>
            <button class="ghost" onClick={s.logout}>{t('返回主菜单','Back to menu')}</button>
          </div>
        </Match>
        <Match when={true}>
          <h2 class="row"><Icon class="spin" name="auto"/>
            {s.phase() === 'reconnecting' ? t('连接中断，正在重连…','Reconnecting…') : t('正在进入世界…','Entering the world…')}
          </h2>
          <button class="ghost" onClick={() => s.end()}>{t('返回主菜单','Return to menu')}</button>
        </Match>
      </Switch>
      <Show when={s.error()}><p role="alert" class="error">{label(s.error())}</p></Show>
    </main>
  </div>;
}
