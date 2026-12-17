import { useState } from "react";
import { Recipes } from "./Recipes";
import { Quality } from "./Quality";
import { AdminMenu } from "./AdminMenu";
import { AdminRecords } from "./AdminRecords";
import { RatingAnalytics } from "./RatingAnalytics";
import { ReviewManagement } from "./Reviews";

const sections = {
  menu: "Меню",
  recipes: "Рецептуры",
  reviews: "Отзывы",
  quality: "Контроль качества",
  analytics: "Аналитика",
  visitors: "Посетители",
  audit: "Журнал",
};

export function Admin({ adminID, editorDish = "" }: { adminID: number; editorDish?: string }) {
  const [section, setSection] = useState<keyof typeof sections>("menu");
  const [visited, visit] = useState({ recipes: false, quality: false });
  const [recipeDish, setRecipeDish] = useState(0);
  const [revision, refresh] = useState(0);
  return (
    <div className="admin-book">
      <div className="admin-heading">
        <h1>Управление рестораном</h1>
        <a href="#/" className="paper-button">
          Открыть меню <span aria-hidden="true">↗</span>
        </a>
      </div>
      <div className="admin-bookmarks" role="group" aria-label="Разделы кабинета">
        {(Object.keys(sections) as (keyof typeof sections)[]).map((key) => (
          <button
            type="button"
            key={key}
            aria-pressed={section === key}
            aria-controls="admin-paper"
            onClick={() => {
              setSection(key);
              if (key === "recipes" || key === "quality") visit((v) => ({ ...v, [key]: true }));
              if (key !== "recipes") setRecipeDish(0);
            }}
          >
            {sections[key]}
          </button>
        ))}
      </div>
      <div id="admin-paper" className="paper-panel admin-paper" role="region" aria-label={sections[section]}>
        <div hidden={section !== "menu"}>
          <AdminMenu
            adminID={adminID}
            editorDish={editorDish}
            revisionKey={revision}
            openRecipe={(id) => {
              visit((v) => ({ ...v, recipes: true }));
              setRecipeDish(id);
              setSection("recipes");
            }}
          />
        </div>
        {visited.recipes && (
          <div hidden={section !== "recipes"}>
            <Recipes active={section === "recipes"} initialDish={recipeDish} changed={() => refresh((n) => n + 1)} />
          </div>
        )}
        {visited.quality && (
          <div hidden={section !== "quality"}>
            <Quality active={section === "quality"} />
          </div>
        )}
        {section === "reviews" && <ReviewManagement admin />}
        {section === "analytics" && <RatingAnalytics />}
        {(section === "visitors" || section === "audit") && <AdminRecords key={section} visitors={section === "visitors"} />}
      </div>
    </div>
  );
}
