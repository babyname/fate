export const sameNameSources = {
  hubei: {
    scope: '湖北公安 · 打开即可查询',
    shortScope: '湖北',
    agency: '湖北公安政务服务平台',
    url: 'https://wsgaj.chutianyun.gov.cn/weixin/#/renameQuery',
    instructions: '打开后直接输入姓名查询，无需验证码，全国用户均可使用。',
  },
  jiangsu: {
    scope: '江苏省',
    shortScope: '江苏',
    agency: '江苏公安',
    url: 'https://ythpt.jsga.gov.cn/jsgawx/tongming/tmcx.html',
    instructions: '打开后粘贴全名查询江苏省内人数。也可在「苏服办」搜索「重名查询」。',
  },
  shandong: {
    scope: '山东省',
    shortScope: '山东',
    agency: '山东公安',
    url: 'https://msjw.gat.shandong.gov.cn/populationclient/search.shtml',
    instructions: '打开后粘贴全名并填写验证码，查询山东省内人数。',
  },
  nationwide: {
    scope: '全国（公安部，需登录）',
    shortScope: '全国',
    agency: '公安部政务服务平台',
    url: 'https://ywtb.mps.gov.cn/newhome/portal/bmcx?Pattern=normalPattern',
    instructions: '打开的是公安部平台首页；登录后点「便民应用 → 查询同名人数」，选择「全国」查询。',
  },
};

export type SameNameSource = keyof typeof sameNameSources;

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
