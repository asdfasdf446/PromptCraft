import { createSignal } from 'solid-js';

export const [language, setLanguage] = createSignal<'zh' | 'en'>(localStorage.getItem('pc.lang') === 'en' ? 'en' : 'zh');
export const t = (zh:string, en:string) => language() === 'zh' ? zh : en;
export function switchLocale() {
  setLanguage(l => l === 'zh' ? 'en' : 'zh');
  localStorage.setItem('pc.lang', language());
}
const zh: Record<string,string> = {
  practice_ended:'练习连接中断，请重新开始', query_state:'角色状态', query_world:'可见世界', dismantle:'拆除', dismantled:'已拆除',
  server_full:'服务器人数已满', protected:'对方在新手保护期内', duplicate_request:'重复指令已忽略',
  invalid_model:'该角色不可用，请重新选择', spawn_failed:'附近没有安全的出生地点', character_exists:'已有角色',
  malformed_message:'指令过长或格式不正确', practice_paused:'请先继续练习', northeast:'东北', northwest:'西北',
  southeast:'东南', southwest:'西南', plan:'共同建造', contribute:'投入材料', planned:'已开始共建', contributed:'已投入材料',
  Guest:'旅行者', grass:'草地', forest:'林地', rock:'石滩', water:'水源', tree:'树木', wood:'木材',
  stone:'石头', apple:'苹果', fiber:'纤维', axe:'石斧', spear:'木矛', wolf:'野狼', player:'角色',
  campfire:'营火', chest:'储物箱', shelter:'简易住所', workbench:'工作台', farm:'农田', drop:'掉落物',
  move:'移动', goto:'前往', attack:'攻击', gather:'采集', eat:'进食', drink:'饮水', craft:'制作',
  equip:'装备', build:'建造', store:'存放', take:'取出', home:'回营', interact:'互动', auto:'自动化',
  cancel:'清空', pause:'暂停', resume:'继续', remove:'移除', off:'手动', survive:'维持生存',
  moved:'已移动', arrived:'已到达', hit:'命中目标', gathered:'已采集', ate:'已进食', drank:'已饮水',
  crafted:'制作完成', equipped:'已装备', built:'建造完成', stored:'已入库', taken:'已取出', dropped:'已放下',
  rested:'已休息', harvested:'已收获', canceled:'已取消', paused:'已暂停', resumed:'已继续', removed:'已移除',
  blocked:'前方被挡住了', no_path:'找不到可行路线', no_target:'附近没有找到目标', out_of_range:'目标超出范围',
  full:'超出负重或已满', exhausted:'体力不足，稍后再试', missing_item:'背包里没有这件物品', missing_materials:'缺少材料',
  no_space:'附近没有可用空地', empty:'没有可取物品', private:'没有使用权限', not_ready:'还未准备好',
  dead:'生命已结束', thirst:'脱水', hunger:'饥饿', combat:'战斗', invalid_batch:'每批可输入 1～10 条命令',
  auth_failed:'登录已过期，请重新登录', duplicate_login:'该账号已在其他窗口连接', credentials:'请检查用户名和密码',
  taken_name:'该用户名已存在', unavailable:'连接失败，请稍后重试', protocol:'无法解析服务器响应', invalid_command:'指令无效',
  queue_full:'队列已满，请稍后再试', unit_mismatch:'角色归属错误', unit_not_found:'未找到当前角色',
  world_full:'世界人数已满', 'world full':'世界人数已满', rate_limited:'操作过于频繁，稍后再试',
  north:'北', south:'南', east:'东', west:'西', up:'北', down:'南', left:'西', right:'东',
  bunny:'兔子', cat:'猫', dog:'小狗', pig:'小猪', cow:'奶牛', hog:'野猪', chick:'小鸡', tiger:'老虎',
  lion:'狮子', parrot:'鹦鹉', fish:'鱼', elephant:'大象', monkey:'猴子', giraffe:'长颈鹿', caterpillar:'毛毛虫'
};

export function label(key: string) {
  if (language() === 'zh' && Object.hasOwn(zh, key)) return zh[key]!;
  const name = key.replaceAll('_', ' ');
  return name.charAt(0).toUpperCase() + name.slice(1);
}
export function actionName(command: string) {
  return command.replace(/^(move|attack)_/, '$1 ').split(' ').map(label).join(' ');
}

export const animals = ['bunny','cat','dog','pig','cow','chick','tiger','lion','elephant','hog','parrot','fish','monkey','giraffe','caterpillar'];
export const animal = (model:string) => model.replace(/^.*animal-/, '').replace('.glb','');

export const resourceNames = ['apple','wood','stone','fiber'];
export const recipes: Array<{id:string; cost: Record<string,number>; purpose: [string,string]; building?: boolean}> = [
  {id:'axe', cost:{wood:2,stone:1,fiber:1}, purpose:['砍树更快，完成后自动装备','Chop trees faster. Equips on crafting.']},
  {id:'spear', cost:{wood:2,stone:1}, purpose:['用于战斗，完成后自动装备','For combat. Equips on crafting.']},
  {id:'campfire', building:true, cost:{wood:3,stone:2}, purpose:['在火边休息，恢复生命和体力','Rest nearby to recover health and stamina.']},
  {id:'chest', building:true, cost:{wood:4}, purpose:['存放物资，接收自动采集的收获','Store goods and receive automated deliveries.']},
  {id:'shelter', building:true, cost:{wood:6,fiber:2}, purpose:['建立营地，回家休息','Set a home and rest.']},
  {id:'workbench', building:true, cost:{wood:4,stone:2}, purpose:['靠近工作台可加快制作','Craft faster near a workbench.']},
  {id:'farm', building:true, cost:{wood:3,fiber:1}, purpose:['定期产出苹果，点击收获','Grows apples. Select to harvest.']},
];

export const steps: Array<[string,string,string,string]> = [
  ['move','在地面走几步','Walk on the grass','move north'],
  ['gather_apple','采摘 3 个苹果','Gather 3 apples','gather apple 3'],
  ['eat','吃一个苹果','Eat an apple','eat apple'],
  ['drink','在水边饮水','Drink by the water','drink'],
  ['gather_wood','拾取木材','Gather wood','gather wood 2'],
  ['gather_stone','拾取石头','Gather stone','gather stone'],
  ['gather_fiber','采集纤维','Gather fiber','gather fiber'],
  ['craft_axe','制作石斧','Craft an axe','craft axe'],
  ['build_campfire','建造营火','Build a campfire','build campfire'],
  ['build_chest','建造储物箱','Build a chest','build chest'],
  ['build_shelter','搭建住所','Build a shelter','build shelter'],
  ['auto_store','让角色采集木材并入库','Automate wood collection and storage','auto wood'],
];

export const tabs = [
  ['inventory','bag','背包','Bag','B'],
  ['craft','craft','工坊','Craft','C'],
  ['auto','auto','自动','Auto','R'],
  ['queue','queue','行动','Tasks','Q'],
  ['guide','guide','手册','Guide','G']
] as const;
export type Panel = typeof tabs[number][0] | 'settings';
export const [low,setLow] = createSignal(localStorage.getItem('pc.low') === 'true');
export const [sound,setSound] = createSignal(localStorage.getItem('pc.sound') !== 'false');
export const [hints,setHints] = createSignal(localStorage.getItem('pc.hints') !== 'false');

export function clock(tick:number) {
  const minutes = Math.floor((tick + 9600) / 20);
  const two = (n:number) => String(n).padStart(2,'0');
  return {
    day:Math.floor(minutes / 1440) + 1,
    stamp:two(Math.floor(minutes / 60) % 24) + ':' + two(minutes % 60),
    night:minutes % 1440 >= 1200 || minutes % 1440 < 360
  };
}
