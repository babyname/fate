import { useState } from 'react';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from '@/components/ui/dialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { SameNameLookupButton } from '@/components/naming/SameNameLookup';
import { getConstellationInfo } from '@/lib/constellation';
import { wuGeFields, wuGeLuckColor } from '@/lib/wu-ge';
import { Printer, Star, Flame, Sparkles, Hexagon, BookOpen, Zap } from 'lucide-react';
import type { NameResult } from '@/types/api';

interface NameDetailModalProps {
  name: NameResult | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const wuxingColors: Record<string, string> = {
  金: 'text-amber-300',
  木: 'text-green-400',
  水: 'text-blue-400',
  火: 'text-red-400',
  土: 'text-yellow-600',
};

export function NameDetailModal({ name, open, onOpenChange }: NameDetailModalProps) {
  const [meaningExpanded, setMeaningExpanded] = useState(false);
  if (!name) return null;

  const poetrySources = [
    { char: name.char1.char, origin: name.char1.poetry_origin },
    { char: name.char2.char, origin: name.char2.poetry_origin },
  ].filter((item) => item.origin && item.origin.title);
  const meaning1 = name.char1.meaning || '无释义';
  const meaning2 = name.char2.meaning || '无释义';
  const meaningLimit = 90;
  const constellation = getConstellationInfo(name.bazi?.constellation);
  const zodiacLabel = name.zodiac
    ? `${name.zodiac.zodiac}（${name.zodiac.branch}）`
    : (name.bazi?.zodiac || '—');
  const constellationLabel = constellation?.name || name.bazi?.constellation || '—';

  const handlePrint = () => {
    const printContent = `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"><title>${name.full_name} - FATE</title>
<style>
body{font-family:"Microsoft YaHei",serif;max-width:600px;margin:40px auto;padding:20px;color:#333}
h1{text-align:center;font-size:2.5em;margin-bottom:0}
h2{border-bottom:1px solid #ddd;padding-bottom:4px;margin-top:24px}
table{width:100%;border-collapse:collapse;margin:8px 0}
td,th{border:1px solid #ddd;padding:6px 10px;text-align:center;font-size:13px}
th{background:#f5f5f5}
.score{text-align:center;font-size:3em;font-weight:bold;color:#e5a100}
</style></head>
<body>
<h1>${name.full_name}</h1>
<p style="text-align:center;color:#666">${name.char1.pinyin} ${name.char2.pinyin} | ${name.strokes}画</p>
<div class="score">${name.score.toFixed(2)}<span style="font-size:16px;color:#666"> / ${name.grade}</span></div>
<h2>释义</h2>
<p>${name.char1.meaning || '无'}；${name.char2.meaning || '无'}</p>
${poetrySources.length > 0 ? `<h2>诗词出处</h2>` + poetrySources.map(({ char, origin }) => `<p>${char} — ${origin?.dynasty}·${origin?.author}《${origin?.title}》</p>${origin?.sentence ? `<p style="font-style:italic;color:#666">${origin.sentence}</p>` : ''}`).join('') : ''}
<h2>五格分析</h2>
<table>
<tr><th>格</th><th>笔画</th><th>吉凶</th><th>五行</th></tr>
<tr><td>天格</td><td>${name.wu_ge.tian_ge.stroke}</td><td>${name.wu_ge.tian_ge.lucky}</td><td>${name.wu_ge.tian_ge.yin_yang_wu_xing}</td></tr>
<tr><td>人格</td><td>${name.wu_ge.ren_ge.stroke}</td><td>${name.wu_ge.ren_ge.lucky}</td><td>${name.wu_ge.ren_ge.yin_yang_wu_xing}</td></tr>
<tr><td>地格</td><td>${name.wu_ge.di_ge.stroke}</td><td>${name.wu_ge.di_ge.lucky}</td><td>${name.wu_ge.di_ge.yin_yang_wu_xing}</td></tr>
<tr><td>外格</td><td>${name.wu_ge.wai_ge.stroke}</td><td>${name.wu_ge.wai_ge.lucky}</td><td>${name.wu_ge.wai_ge.yin_yang_wu_xing}</td></tr>
<tr><td>总格</td><td>${name.wu_ge.zong_ge.stroke}</td><td>${name.wu_ge.zong_ge.lucky}</td><td>${name.wu_ge.zong_ge.yin_yang_wu_xing}</td></tr>
</table>
<h2>三才</h2><p>${name.san_cai} — ${name.san_cai_luck}</p><p>${name.san_cai_detail}</p>
<h2>周易</h2><p>本卦: ${name.zhou_yi.ben_gua_name} — ${name.zhou_yi.ben_gua_ji_xiong}</p><p>${name.zhou_yi.ben_gua_desc || ''} ${name.zhou_yi.da_xiang || ''}</p><p>变卦: ${name.zhou_yi.bian_gua_name || '—'} — ${name.zhou_yi.bian_gua_ji_xiong || ''}</p><p>${name.zhou_yi.bian_gua_desc || ''}</p><p>${name.zhou_yi.dong_yao_desc || ''} ${name.zhou_yi.dong_yao_ji_xiong || ''} ${name.zhou_yi.dong_yao_ci || ''}</p>
${name.bazi ? `<h2>八字</h2><p>四柱: ${name.bazi.four_pillars.join(' ')}</p><p>纳音: ${name.bazi.na_yin.join(' ')}</p>` : ''}
${name.wu_xing ? `<h2>五行</h2><p>喜(计分): ${name.wu_xing.xi} | 忌(计分): ${name.wu_xing.ji}</p><p>日主强弱: ${name.wu_xing.ri_zhu_qiang_ruo || '—'} | 调候神: ${name.wu_xing.tiao_hou_shen || '—'}</p><p>用神(参考): ${name.wu_xing.yong_shen || '—'} | 仇神(参考): ${name.wu_xing.chou_shen || '—'} | 格局(参考): ${name.wu_xing.geju_name || '—'}</p><p>${name.wu_xing.analysis}</p>` : ''}
${(name.zodiac || name.bazi?.zodiac || name.bazi?.constellation) ? `<h2>生肖与星座</h2><p>生肖: ${zodiacLabel} | 星座: ${constellationLabel}${constellation ? `（${constellation.dates} · ${constellation.element}）` : ''}</p>${name.zodiac ? `<p>字表: ${name.zodiac.asset_version} | 喜用字: ${name.zodiac.favored_chars.join('、') || '无命中'} | 忌用字: ${name.zodiac.taboo_chars.join('、') || '无命中'}</p><p>${name.zodiac.note || ''}</p>` : ''}${constellation ? `<p>${constellation.analysis} ${constellation.namingHint}</p><p>说明：星座分析仅作文化参考，不参与评分。</p>` : ''}` : ''}
<h2>评分明细</h2>
<table>
<tr><th>维度</th><th>得分</th></tr>
<tr><td>文化印象</td><td>${Number(name.score_detail.wen_hua_yin_xiang).toFixed(2)}</td></tr>
<tr><td>五行八字</td><td>${Number(name.score_detail.wu_xing_ba_zi).toFixed(2)}</td></tr>
<tr><td>生肖</td><td>${Number(name.score_detail.sheng_xiao).toFixed(2)}</td></tr>
<tr><td>五格数理</td><td>${Number(name.score_detail.wu_ge_shu_li).toFixed(2)}</td></tr>
<tr><td>音韵</td><td>${Number(name.score_detail.yin_yun).toFixed(2)}</td></tr>
</table>
</body></html>`;
    const win = window.open('', '_blank');
    if (win) {
      win.document.write(printContent);
      win.document.close();
      win.print();
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[85vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-3">
            <span className="text-3xl font-serif font-bold text-gradient-celestial">
              {name.full_name}
            </span>
            <span className="text-sm font-mono text-muted-foreground">
              {name.char1.pinyin} {name.char2.pinyin}
            </span>
          </DialogTitle>
          <DialogDescription className="sr-only">
            {name.full_name}的详细命名分析报告
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <Star className="h-5 w-5 text-amber-400" />
              <span className="text-2xl font-bold font-mono text-gradient-stardust">
                {name.score.toFixed(2)}
              </span>
              <span className="text-sm text-muted-foreground">综合评分</span>
              <Badge variant="celestial">{name.grade}</Badge>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <SameNameLookupButton fullName={name.full_name} />
              {name.wu_ge && name.zhou_yi && (
                <Button variant="outline" size="sm" onClick={handlePrint}>
                  <Printer className="h-4 w-4" />
                  打印
                </Button>
              )}
            </div>
          </div>

          {poetrySources.length > 0 && (
            <div className="glass-card p-4 space-y-3 border-amber-500/20">
              <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
                <BookOpen className="h-4 w-4 text-amber-400" />
                诗词出处
              </h3>
              {poetrySources.map(({ char, origin }) => (
                <div key={char} className="space-y-1.5 pl-2 border-l-2 border-amber-500/30">
                  <div className="flex items-center gap-2">
                    <span className="font-serif text-lg text-amber-300">{char}</span>
                    <span className="text-xs text-muted-foreground">
                      {origin?.dynasty}·{origin?.author}《{origin?.title}》
                    </span>
                  </div>
                  {origin?.sentence && (
                    <p className="text-sm text-foreground/80 font-serif leading-relaxed italic">
                      {origin.sentence}
                    </p>
                  )}
                </div>
              ))}
            </div>
          )}

          {(name.char1.is_xi_yong || name.char2.is_xi_yong) && (
            <div className="glass-card p-4 space-y-2 border-blue-500/20">
              <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
                <Zap className="h-4 w-4 text-blue-400" />
                八字喜用
              </h3>
              <p className="text-sm text-foreground/80">
                {name.char1.is_xi_yong && <span className="text-blue-300 font-serif">「{name.char1.char}」</span>}
                {name.char1.is_xi_yong && name.char2.is_xi_yong && '、'}
                {name.char2.is_xi_yong && <span className="text-blue-300 font-serif">「{name.char2.char}」</span>}
                为八字喜用神之字，五行与命局相合
              </p>
              <div className="flex gap-2">
                {name.char1.is_xi_yong && (
                  <Badge variant="celestial" className="text-xs gap-1">
                    <Zap className="h-2.5 w-2.5" />
                    {name.char1.char} 喜用字
                  </Badge>
                )}
                {name.char2.is_xi_yong && (
                  <Badge variant="celestial" className="text-xs gap-1">
                    <Zap className="h-2.5 w-2.5" />
                    {name.char2.char} 喜用字
                  </Badge>
                )}
              </div>
            </div>
          )}

          <div className="glass-card p-4 space-y-2">
            <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-blue-400" />
              释义
            </h3>
            <div className="space-y-1">
              <p className="text-sm leading-relaxed text-foreground/80">
                <span className="font-serif text-lg">{name.char1.char}</span> —{' '}
                {meaningExpanded || meaning1.length <= meaningLimit ? meaning1 : `${meaning1.slice(0, meaningLimit)}…`}
              </p>
              <p className="text-sm leading-relaxed text-foreground/80">
                <span className="font-serif text-lg">{name.char2.char}</span> —{' '}
                {meaningExpanded || meaning2.length <= meaningLimit ? meaning2 : `${meaning2.slice(0, meaningLimit)}…`}
              </p>
            </div>
            {(meaning1.length > meaningLimit || meaning2.length > meaningLimit) && (
              <button
                type="button"
                onClick={() => setMeaningExpanded((v) => !v)}
                className="text-xs text-blue-300 hover:underline"
              >
                {meaningExpanded ? '收起释义' : '展开全文'}
              </button>
            )}
          </div>

          {name.wu_ge && <div className="glass-card p-4 space-y-3">
            <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
              <Hexagon className="h-4 w-4 text-violet-400" />
              五格分析
            </h3>
            <div className="grid grid-cols-5 gap-2 text-center">
              {wuGeFields.map(({ key, label }) => {
                const ge = name.wu_ge[key];
                return (
                  <div key={key} className="space-y-1">
                    <p className="text-xs text-muted-foreground">{label}</p>
                    <p className="text-lg font-mono font-bold text-foreground">{ge.stroke}</p>
                    <p className={`text-xs ${wuGeLuckColor(ge.lucky)}`}>{ge.lucky}</p>
                    <p className="text-xs text-muted-foreground">{ge.yin_yang_wu_xing}</p>
                  </div>
                );
              })}
            </div>
          </div>}

          <div className="glass-card p-4 space-y-2">
            <h3 className="text-sm font-medium text-foreground">三才配置</h3>
            <div className="flex items-center gap-3">
              <span className="font-mono text-lg text-foreground">{name.san_cai}</span>
              <Badge variant={name.san_cai_luck === '吉' || name.san_cai_luck === '大吉' ? 'celestial' : 'destructive'}>
                {name.san_cai_luck}
              </Badge>
            </div>
            <p className="text-xs text-muted-foreground">{name.san_cai_detail}</p>
            <div className="grid grid-cols-2 gap-2 text-xs text-muted-foreground">
              <p>基础运: {name.ji_chu_yun}</p>
              <p>成功运: {name.cheng_gong_yun}</p>
              <p className="col-span-2">人际关系: {name.ren_ji_guan_xi}</p>
            </div>
          </div>

          {name.wu_xing && (
            <div className="glass-card p-4 space-y-3">
              <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
                <Flame className="h-4 w-4 text-orange-400" />
                五行分析
              </h3>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div><span className="text-muted-foreground">喜（计分）: </span><span className={wuxingColors[name.wu_xing.xi] || ''}>{name.wu_xing.xi}</span></div>
                <div><span className="text-muted-foreground">忌（计分）: </span><span className={wuxingColors[name.wu_xing.ji] || ''}>{name.wu_xing.ji}</span></div>
                <div><span className="text-muted-foreground">日主强弱: </span><span>{name.wu_xing.ri_zhu_qiang_ruo || '—'}</span></div>
                <div><span className="text-muted-foreground">调候神: </span><span>{name.wu_xing.tiao_hou_shen || '—'}</span></div>
                <div><span className="text-muted-foreground">用神（参考）: </span><span>{name.wu_xing.yong_shen || '—'}</span></div>
                <div><span className="text-muted-foreground">仇神（参考）: </span><span>{name.wu_xing.chou_shen || '—'}</span></div>
                <div><span className="text-muted-foreground">格局（参考）: </span><span>{name.wu_xing.geju_name || '—'}</span></div>
              </div>
              <p className="text-xs text-muted-foreground">{name.wu_xing.analysis}</p>
              <p className="text-[11px] text-muted-foreground/80">说明：喜/忌取自平衡法并参与评分；用神、仇神、格局与调候为命理参考口径，不改变候选排序。</p>
            </div>
          )}

          {name.bazi && (
            <div className="glass-card p-4 space-y-2">
              <h3 className="text-sm font-medium text-foreground">八字</h3>
              <div className="grid grid-cols-4 gap-1 text-center text-sm">
                {name.bazi.four_pillars.map((p, i) => (
                  <div key={i}>
                    <p className="font-mono text-foreground">{p}</p>
                    <p className="text-xs text-muted-foreground">{name.bazi!.five_elements[i]}</p>
                    <p className="text-xs text-muted-foreground">{name.bazi!.na_yin[i]}</p>
                  </div>
                ))}
              </div>
            </div>
          )}

          {(name.zodiac || name.bazi?.zodiac || name.bazi?.constellation) && (
            <div className="glass-card p-4 space-y-3">
              <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
                <Flame className="h-4 w-4 text-emerald-400" />
                生肖与星座
              </h3>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div><span className="text-muted-foreground">生肖: </span><span className="text-foreground">{zodiacLabel}</span></div>
                <div><span className="text-muted-foreground">星座: </span><span className="text-foreground">{constellationLabel}</span></div>
                {constellation && (
                  <>
                    <div><span className="text-muted-foreground">日期范围: </span><span>{constellation.dates}</span></div>
                    <div><span className="text-muted-foreground">四象元素: </span><span>{constellation.element}</span></div>
                  </>
                )}
                {name.zodiac && (
                  <>
                    <div><span className="text-muted-foreground">字表版本: </span><span className="font-mono text-xs">{name.zodiac.asset_version}</span></div>
                    <div><span className="text-muted-foreground">喜用字: </span><span>{name.zodiac.favored_chars.length ? name.zodiac.favored_chars.join('、') : '无命中'}</span></div>
                    <div className="col-span-2"><span className="text-muted-foreground">忌用字: </span><span>{name.zodiac.taboo_chars.length ? name.zodiac.taboo_chars.join('、') : '无命中'}</span></div>
                  </>
                )}
              </div>
              {name.zodiac?.note && <p className="text-xs text-muted-foreground">{name.zodiac.note}</p>}
              {constellation && (
                <div className="space-y-1">
                  <p className="text-xs text-muted-foreground">{constellation.analysis}</p>
                  <p className="text-xs text-muted-foreground">{constellation.namingHint}</p>
                  <p className="text-[11px] text-muted-foreground/80">说明：星座分析仅作文化参考，不参与评分与候选排序。</p>
                </div>
              )}
            </div>
          )}

          <div className="glass-card p-4 space-y-3">
            <h3 className="text-sm font-medium text-foreground flex items-center gap-2">
              <Star className="h-4 w-4 text-amber-400" />
              评分明细
            </h3>
            {([
              { key: 'wen_hua_yin_xiang', label: '文化印象' },
              { key: 'wu_xing_ba_zi', label: '五行八字' },
              { key: 'sheng_xiao', label: '生肖' },
              { key: 'wu_ge_shu_li', label: '五格数理' },
              { key: 'yin_yun', label: '音韵' },
            ] as const).map(({ key, label }) => {
              const score = name.score_detail[key as keyof typeof name.score_detail];
              return (
                <div key={key} className="flex items-center gap-3">
                  <span className="w-16 text-xs text-muted-foreground">{label}</span>
                  <div className="flex-1 h-2 rounded-full bg-white/5 overflow-hidden">
                    <div
                      className="h-full rounded-full bg-gradient-to-r from-blue-500 to-violet-500 transition-all"
                      style={{ width: `${score}%` }}
                    />
                  </div>
                  <span className="text-xs font-mono text-muted-foreground w-12 text-right">{Number(score).toFixed(2)}</span>
                </div>
              );
            })}
          </div>

          {name.zhou_yi && (
            <div className="glass-card p-4 space-y-3">
              <h3 className="text-sm font-medium text-foreground">周易卦象</h3>
              <div className="space-y-1.5">
                <p className="text-sm text-foreground">
                  <span className="text-xs text-muted-foreground mr-2">本卦</span>
                  <span className="font-serif font-semibold">{name.zhou_yi.ben_gua_name}</span>
                  <Badge
                    variant={name.zhou_yi.ben_gua_ji_xiong === '吉' ? 'celestial' : 'outline'}
                    className="ml-2 text-xs"
                  >
                    {name.zhou_yi.ben_gua_ji_xiong}
                  </Badge>
                </p>
                {name.zhou_yi.ben_gua_desc && (
                  <p className="text-xs leading-relaxed text-foreground/80">{name.zhou_yi.ben_gua_desc}</p>
                )}
                {name.zhou_yi.da_xiang && (
                  <p className="text-xs leading-relaxed text-muted-foreground">大象：{name.zhou_yi.da_xiang}</p>
                )}
                {name.zhou_yi.ben_gua_tuan_text && (
                  <p className="text-xs leading-relaxed text-muted-foreground">彖传：{name.zhou_yi.ben_gua_tuan_text}</p>
                )}
              </div>
              {name.zhou_yi.bian_gua_name && (
                <div className="space-y-1.5 pl-3 border-l-2 border-violet-500/30">
                  <p className="text-sm text-foreground">
                    <span className="text-xs text-muted-foreground mr-2">变卦</span>
                    <span className="font-serif font-semibold">{name.zhou_yi.bian_gua_name}</span>
                    {name.zhou_yi.bian_gua_ji_xiong && (
                      <Badge variant="outline" className="ml-2 text-xs">{name.zhou_yi.bian_gua_ji_xiong}</Badge>
                    )}
                  </p>
                  {name.zhou_yi.bian_gua_desc && (
                    <p className="text-xs leading-relaxed text-foreground/80">{name.zhou_yi.bian_gua_desc}</p>
                  )}
                </div>
              )}
              {name.zhou_yi.dong_yao_desc && (
                <div className="space-y-1.5 pl-3 border-l-2 border-amber-500/30">
                  <p className="text-xs text-foreground">
                    {name.zhou_yi.dong_yao_desc}
                    {name.zhou_yi.dong_yao_ji_xiong && (
                      <span className="ml-2 text-muted-foreground">吉凶：{name.zhou_yi.dong_yao_ji_xiong}</span>
                    )}
                  </p>
                  {name.zhou_yi.dong_yao_ci && (
                    <p className="text-xs leading-relaxed text-foreground/80">爻辞：{name.zhou_yi.dong_yao_ci}</p>
                  )}
                </div>
              )}
            </div>
          )}

          {name.interpret && (
            <div className="glass-card p-4 space-y-2">
              <h3 className="text-sm font-medium text-foreground">综合解读</h3>
              <p className="text-sm leading-relaxed text-foreground/80 font-serif">
                {name.interpret}
              </p>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
