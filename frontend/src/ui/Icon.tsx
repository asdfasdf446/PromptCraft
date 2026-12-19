import { Show } from 'solid-js';

const paths: Record<string, string> = {
  heart:'M12 21 3 12A5.8 5.8 0 0 1 12 5a5.8 5.8 0 0 1 9 7Z',
  bolt:'M14 2 4 14h7l-1 8 10-13h-7Z',
  water:'M12 2C9 6 5 11 5 15a7 7 0 0 0 14 0c0-4-4-9-7-13Zm-4 13q0 3 3 4',
  apple:'M12 8C1 3 1 19 9 22l3-1 3 1C23 19 23 3 12 8Zm0 0Q11 1 18 2q0 5-6 6ZM9 3l2 2',
  fiber:'M21 3C14 7 4 3 4 14a7 7 0 0 0 7 7C21 21 21 11 21 3ZM3 22l13-12M9 16v-5m0 5h5',
  tree:'M12 2 5 11h3L3 18h18l-5-7h3ZM12 18v4',
  wood:'M3 11a4 5 0 1 1 6 7l-1 1a4 5 0 0 1-5-8ZM3 11 14 4c6-3 11 5 6 8L8 19m5-9 5-3M5 15l1-1',
  stone:'m3 18-1-6 7-8 10 2 3 9-6 5Z M3 12l7-1 6 9m-6-9 9-5',
  bag:'M5 21h14q2 0 2-2l-1-8a8 8 0 0 0-16 0l-1 8q0 2 2 2ZM7 20v-5a2 2 0 0 1 2-2h6q2 0 2 2v5m-8-4h5M9 4a3 3 0 0 1 6 0m-6 5h6',
  craft:'m3 19 9-10 3 3-9 10-3-3Zm5-11 3-5h4l6 6-4 4-5-5Zm-3-3 2-2m11 13 3 3',
  axe:'M3 20 17 3l2 2L6 22Zm8-10 8 7 4-7-6-3',
  spear:'M3 21 18 6m-4 0 8-4-4 8-3-1Z',
  chest:'M2 10V8q0-4 4-4h12q4 0 4 4v12H2ZM2 10h8m4 0h8m-12-1h4v5h-4ZM6 4v16M18 4v16',
  workbench:'M2 7h20v4H2ZM6 11v10m12-10v10M6 16h12M7 7V3h7v4',
  shelter:'m2 20 12-18M22 20 10 2M3 19h18m-13 0 4-7 4 7',
  campfire:'M8 15Q3 11 8 6l1 3q4-3 2-7 9 4 5 9l3-1q0 4-3 5M4 17l16 5m0-5L4 22',
  farm:'M12 15V9M12 11Q2 13 3 4q9 0 9 7Zm0-3q0-6 9-6 0 8-9 6ZM2 16q10-4 20 0M3 21q10-6 19 0m-12 1 5-3',
  wolf:'M3 3l6 4h6l6-4-1 11-8 8-8-8Zm6 10-2-2m8 2 2-2m-7 6h4l-2 2Z',
  auto:'M9 5H7a7 7 0 0 0-5 6m7-6L6 2m3 3L6 8m9 11h2a7 7 0 0 0 5-6m-7 6 3 3m-3-3 3-3M10 9v6l5-3Z',
  queue:'M9 5h12M9 12h12M9 19h12M3 5h1M3 12h1M3 19h1',
  player:'M12 13a5 5 0 1 0 0-10 5 5 0 0 0 0 10Zm-9 9q0-7 9-7t9 7',
  guest:'M11 2 3 10l9 11 9-11-8-8m-1 19V10M3 10h18',
  sun:'M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10ZM12 1v2m0 18v2M1 12h2m18 0h2M4 4l2 2m12 12 2 2M4 20l2-2M18 6l2-2',
  moon:'M20 16A9.5 9.5 0 0 1 9 3a9.5 9.5 0 1 0 11 13Z',
  guide:'M3 4q4-2 9 1 5-3 9-1v16q-4-2-9 1-5-3-9-1ZM12 5v16M6 8l3 1M6 12l3 1m6-4 3-1m-3 5 3-1',
  command:'m4 5 7 7-7 7m9 0h7',
  settings:'M4 5h9m4 0h3M4 12h3m4 0h9M4 19h9m4 0h3M13 5a2 2 0 1 0 4 0 2 2 0 1 0-4 0ZM7 12a2 2 0 1 0 4 0 2 2 0 1 0-4 0ZM13 19a2 2 0 1 0 4 0 2 2 0 1 0-4 0Z',
  target:'M12 4a8 8 0 1 0 0 16 8 8 0 1 0 0-16ZM12 2v4m0 12v4M2 12h4m12 0h4M12 11v2',
  flag:'M5 22V4q4-3 8-1t7 0v10q-3 2-7 0t-8 1',
  next:'m9 5 7 7-7 7',
  back:'m15 5-7 7 7 7',
  close:'M5 5l14 14M5 19 19 5',
  check:'m4 12 5 5L20 6',
  go:'M3 12h18m-7-7 7 7-7 7',
  play:'M7 3v18l13-9Z',
  pause:'M8 5v14m8-14v14',
  cancel:'M4 4h16v16H4Z',
  alert:'M12 9v4m0 3v.1M2 20 12 3l10 17Z',
  drop:'m12 2 10 5-10 5L2 7ZM2 7v11l10 5 10-5V7M12 12v11',
  exit:'M11 4H4v16h7m-2-8h13m-5 5 5-5-5-5',
  globe:'M2 12a10 10 0 1 0 20 0 10 10 0 1 0-20 0Zm10-10q-9 10 0 20 9-10 0-20ZM3 12h18'
};

export function Icon(props: { name: string; size?: number; class?: string }) {
  return <svg class={'ico ' + (props.class || '')} width={props.size || 20} height={props.size || 20}
    viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d={paths[props.name] || paths.drop}/>
  </svg>;
}

export function Crest(props: {small?: boolean}) {
  return <div class="brand">
    <svg width={props.small ? 38 : 72} viewBox="0 0 78 72" aria-hidden="true">
      <circle cx="42" cy="31" r="29" fill="var(--amber)"/>
      <path d="M4 55 27 16l8 15 9-15 25 39Z" fill="#e7edbd"/>
      <path d="M0 59 21 28l9 13 11-20 15 21 6-7 15 24Z" fill="var(--pine)"/>
      <path d="m36 35 5-11 7 12-5-3-3 4Z" fill="var(--paper)"/>
      <path d="M0 59q24-11 51 0t25-1l-7 9H10Z" fill="#729666"/>
      <path d="M28 68q-4-6 11-9t0-7q19 3 5 7t0 10Z" fill="var(--paper)"/>
      <path d="M13 54h17L21 34Zm1-10h14l-7-15Zm5 15v-8h4v8Zm35-4h16l-8-19Zm2-10h12l-6-13Zm4 14v-8h4v8Z" fill="#173e33"/>
    </svg>
    <Show when={!props.small}><h1>Prompt<span>Craft</span></h1></Show>
  </div>;
}
