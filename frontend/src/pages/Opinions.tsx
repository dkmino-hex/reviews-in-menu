import type { OpinionSummary, Tone } from "../api/client";

export const toneLabels: Record<Tone, string> = {
  positive: "Позитивные", negative: "Негативные", neutral: "Нейтральные", mixed: "Смешанные",
};
export const toneOrder = Object.keys(toneLabels) as Tone[];

export function Opinions({ summary }: { summary: OpinionSummary }) {
  const tones = toneOrder.filter(tone => (summary.tones[tone] ?? 0) > 0);
  if (!summary.highlights.length && !tones.length) return null;

  const label = [...tones]
    .sort((a, b) => (summary.tones[b] ?? 0) - (summary.tones[a] ?? 0))
    .map(tone => toneLabels[tone].toLocaleLowerCase("ru"))
    .join(", ");
  return <div className="dish-opinions">
    <p className="opinions-title">Что отмечают гости <small>за 30 дней</small></p>
    {tones.length > 0 && <div className="opinion-bar" role="img" aria-label={"Тональность отзывов по убыванию: " + label}>
      {tones.map(tone => <span key={tone} className={"tone-" + tone} style={{ flexGrow: summary.tones[tone] }} title={toneLabels[tone]} />)}
    </div>}
    {summary.highlights.length > 0 && <ul className="opinion-highlights" aria-label="Популярные мнения">
      {summary.highlights.map(opinion => <li key={opinion.tone + ":" + opinion.label} className={"tone-" + opinion.tone}>
        <span>{opinion.label}</span>
      </li>)}
    </ul>}
  </div>;
}
