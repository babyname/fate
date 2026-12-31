export interface ConstellationInfo {
  name: string;
  dates: string;
  element: string;
  analysis: string;
  namingHint: string;
}

// 星座名称与 github.com/godcong/chronos/v2 Constellation.Chinese() 对齐（不含「座」字）。
// 本表仅为文化参考展示，不参与任何评分或候选排序。
export const constellationInfo: Record<string, ConstellationInfo> = {
  白羊: {
    name: '白羊座', dates: '3月21日 – 4月19日', element: '火象',
    analysis: '火象星座，节奏明快、行动力强，常被认为直率而有开创精神。',
    namingHint: '取名可参考明朗、昂扬的字义意象。',
  },
  金牛: {
    name: '金牛座', dates: '4月20日 – 5月20日', element: '土象',
    analysis: '土象星座，稳健务实、重视质感与秩序，常被认为有耐心与审美感。',
    namingHint: '取名可参考温润、踏实、含玉帛意象的字。',
  },
  双子: {
    name: '双子座', dates: '5月21日 – 6月21日', element: '风象',
    analysis: '风象星座，思维活跃、善于表达，常被认为灵动而好奇。',
    namingHint: '取名可参考清朗、通达、有书卷气的字。',
  },
  巨蟹: {
    name: '巨蟹座', dates: '6月22日 – 7月22日', element: '水象',
    analysis: '水象星座，情感细腻、重视家庭与归属感，常被认为体贴温和。',
    namingHint: '取名可参考安宁、柔和、含家国意象的字。',
  },
  狮子: {
    name: '狮子座', dates: '7月23日 – 8月22日', element: '火象',
    analysis: '火象星座，自信大方、表现力强，常被认为热情而有担当。',
    namingHint: '取名可参考光明、磊落、有气度的字。',
  },
  处女: {
    name: '处女座', dates: '8月23日 – 9月22日', element: '土象',
    analysis: '土象星座，细致严谨、条理清晰，常被认为务实而克制。',
    namingHint: '取名可参考清正、端方、含义精微的字。',
  },
  天秤: {
    name: '天秤座', dates: '9月23日 – 10月23日', element: '风象',
    analysis: '风象星座，讲求平衡与协调，常被认为温和、重礼且具审美判断。',
    namingHint: '取名可参考平和、雅致、对称调和的字。',
  },
  天蝎: {
    name: '天蝎座', dates: '10月24日 – 11月22日', element: '水象',
    analysis: '水象星座，感受深刻、专注执着的特质常被强调，内敛而有定力。',
    namingHint: '取名可参考沉静、深邃、有骨力的字。',
  },
  射手: {
    name: '射手座', dates: '11月23日 – 12月21日', element: '火象',
    analysis: '火象星座，向往开阔与远方，常被认为坦荡、乐观而好问。',
    namingHint: '取名可参考开阔、致远、含山川意象的字。',
  },
  摩羯: {
    name: '摩羯座', dates: '12月22日 – 1月19日', element: '土象',
    analysis: '土象星座，克制自律、目标明确，常被认为沉稳而有韧性。',
    namingHint: '取名可参考坚毅、持重、含山石意象的字。',
  },
  水瓶: {
    name: '水瓶座', dates: '1月20日 – 2月18日', element: '风象',
    analysis: '风象星座，独立求新、思路开阔，常被认为富有理性与想象。',
    namingHint: '取名可参考疏朗、别致、有哲思意味的字。',
  },
  双鱼: {
    name: '双鱼座', dates: '2月19日 – 3月20日', element: '水象',
    analysis: '水象星座，感受力丰富、气质柔和，常被认为善解人意且富诗意。',
    namingHint: '取名可参考温润、清逸、含水云意象的字。',
  },
};

export function getConstellationInfo(raw?: string): ConstellationInfo | null {
  if (!raw) return null;
  const key = raw.trim().replace(/座$/, '');
  return constellationInfo[key] ?? null;
}
