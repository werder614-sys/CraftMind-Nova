import {projectLink} from "./details.js";
import {$, el, cover} from "../view.js";

export const roles = {
  "": "Без категории", core: "Кор-моды", addon: "Аддоны",
  library: "Библиотеки", integration: "Связки", optional: "Опциональные"
};

export function groups(items) {
  const result = Object.fromEntries(Object.keys(roles).map(role => [role, []]));
  for (const i of items) if (i.Kind === "mod") result[i.Role || ""].push(i);
  return result;
}

export function baskets(items, disabled, save, remove) {
  const board = $("baskets");
  board.replaceChildren();
  board.hidden = !items.some(i => i.Kind === "mod");
  if (board.hidden) return;
  const clear = () => board.querySelectorAll(".over").forEach(n => n.classList.remove("over"));
  function move(item, role) {
    if (!disabled && (item.Role || "") !== role) save({...item, Role: role});
  }
  for (const [role, list] of Object.entries(groups(items))) {
    const box = el("section","bin");
    box.dataset.role = role;
    const label = el("strong","",role ? roles[role] : "Нераспределённые");
    label.append(el("b","",list.length));
    const cards = el("div","wish-list");
    box.append(label,cards);
    for (const item of list) {
      const row = el("article","wish");
      row.dataset.id = item.ID;
      // Pointer capture keeps moves inside the WebView, independent of OS
      // file drag support (disabled in production on both platforms).
      let start,startTarget;
      const target = e => document.elementFromPoint(e.clientX,e.clientY)?.closest(".bin");
      row.onpointerdown = e => {
        if (disabled || e.button !== 0 || !e.isPrimary || e.target.closest("select,button")) return;
        e.preventDefault();
        startTarget=e.target.closest("[data-project]");
        row.setPointerCapture(e.pointerId);
        start = [e.clientX,e.clientY];
      };
      row.onpointermove = e => {
        if (!start || Math.hypot(e.clientX-start[0], e.clientY-start[1]) < 5) return;
        row.classList.add("moving");
        clear();
        target(e)?.classList.add("over");
      };
      row.onpointerup = e => {
        const bin = target(e);
        if (start && bin && row.classList.contains("moving")) move(item,bin.dataset.role);
        if (start && startTarget && !row.classList.contains("moving")) startTarget.click();
        end();
      };
      function end() {
        start = null;
        row.classList.remove("moving");
        clear();
      }
      row.onpointercancel = row.onlostpointercapture = end;
      const selection = el("select");
      selection.setAttribute("aria-label","Категория · " + item.Title);
      for (const [id,title] of Object.entries(roles)) selection.add(new Option(title,id));
      selection.value = role;
      selection.onchange = () => move(item, selection.value);
      const del = el("button","danger","×");
      del.title = "Убрать из желаемого · " + item.Title;
      del.setAttribute("aria-label",del.title);
      del.onclick = () => remove(item);
      selection.disabled = del.disabled = disabled;
      const title = el("strong","",item.Title);
      title.title = item.Title;
      const description = el("div");
      description.append(title,el("small","",item.Source === "modrinth" ? "Modrinth" : "CurseForge"));
      const icon=cover(item.Icon,item.Title);
      if(item.Source==="modrinth"){
        projectLink(icon,item.ID);
        projectLink(title,item.ID);
      }
      row.append(icon,description,del,selection);
      cards.append(row);
    }
    board.append(box);
  }
}
