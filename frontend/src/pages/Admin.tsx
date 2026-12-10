import { useState } from "react";
import { AdminMenu } from "./AdminMenu";
import { AdminRecords } from "./AdminRecords";
import { RatingAnalytics } from "./RatingAnalytics";
import { ReviewManagement } from "./Reviews";

const sections = { menu: "Меню", reviews: "Отзывы", analytics: "Аналитика", visitors: "Посетители", audit: "Журнал" };

export function Admin({ adminID, editorDish = "" }: { adminID: number; editorDish?: string }) {
  const [section, setSection] = useState<keyof typeof sections>("menu");
  return <div className="admin-book">
    <div className="admin-heading">
      <h1>Управление рестораном</h1>
      <a href="#/" className="paper-button">Открыть меню <span aria-hidden="true">↗</span></a>
    </div>
    <div className="admin-bookmarks" role="group" aria-label="Разделы кабинета">
      {(Object.keys(sections) as (keyof typeof sections)[]).map(key =>
        <button type="button" key={key} aria-pressed={section === key} aria-controls="admin-paper" onClick={() => setSection(key)}>
          {sections[key]}
        </button>)}
    </div>
    <div id="admin-paper" className="paper-panel admin-paper" role="region" aria-label={sections[section]}>
      <div hidden={section !== "menu"}><AdminMenu adminID={adminID} editorDish={editorDish} /></div>
      {section === "reviews" && <ReviewManagement admin />}
      {section === "analytics" && <RatingAnalytics />}
      {(section === "visitors" || section === "audit") &&
        <AdminRecords key={section} visitors={section === "visitors"} />}
    </div>
  </div>;
}
