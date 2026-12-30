export interface SameNameService {
  scope: string;
  shortScope: string;
  agency: string;
  url: string;
  instructions: string;
  steps: string;
  cta: string;
}

export const sameNameSources: Record<string, SameNameService> = {
  hubei: {
    scope: '湖北公安 · 免登录直达',
    shortScope: '湖北',
    agency: '湖北公安政务服务平台',
    url: 'https://wsgaj.chutianyun.gov.cn/weixin/#/renameQuery',
    instructions: '打开后直接显示「查询姓名」输入框，点「查询」即可，无需登录或验证码。',
    steps: '页面实测：输入框占位「请输入姓名」，按钮「查询」。',
    cta: '打开查询',
  },
  jiangsu: {
    scope: '江苏省',
    shortScope: '江苏',
    agency: '江苏公安',
    url: 'https://ythpt.jsga.gov.cn/jsgawx/tongming/tmcx.html',
    instructions: '打开后粘贴全名查询江苏省内人数。也可在「苏服办」搜索「重名查询」。',
    steps: '打开页面后按提示输入姓名查询。',
    cta: '打开查询',
  },
  shandong: {
    scope: '山东省',
    shortScope: '山东',
    agency: '山东公安',
    url: 'https://msjw.gat.shandong.gov.cn/populationclient/search.shtml',
    instructions: '打开后粘贴全名并填写验证码，查询山东省内人数。',
    steps: '打开页面后按提示输入姓名与验证码。',
    cta: '打开查询',
  },
  nationwide: {
    scope: '全国（公安部 · 需登录）',
    shortScope: '全国',
    agency: '公安部政务服务平台',
    url: 'https://ywtb.mps.gov.cn/newhome/portal/bmcx?Pattern=normalPattern',
    instructions: '打开的是平台首页，页面无姓名输入框；需先登录，再在「便民应用」中点击「查询同名人数」。',
    steps: '页面实测：顶部「登录 / 注册」→「便民应用」→「查询同名人数」→ 按提示登录查询。',
    cta: '打开平台首页',
  },
};

export type SameNameSource = 'hubei' | 'jiangsu' | 'shandong' | 'nationwide';

export interface SameNameRecord {
  name: string;
  source: SameNameSource;
  count: number;
  under: boolean;
  recordedAt: string;
}

export function parseSameNameCount(input: string, under: boolean): number | null {
  const value = input.trim().normalize('NFKC');
  if (!/^(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)$/.test(value)) return null;
  const count = Number(value.replace(/,/g, ''));
  return Number.isSafeInteger(count) && (!under || count > 0) ? count : null;
}

export function formatSameNameCount({ count, under }: SameNameRecord): string {
  return `${under ? '少于 ' : ''}${count.toLocaleString('zh-CN')} 人`;
}
