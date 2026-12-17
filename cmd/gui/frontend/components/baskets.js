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
  let moving;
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
    box.ondragover = e => {
      if (!moving) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      clear();
      box.classList.add("over");
    };
    box.ondragleave = e => { if (!box.contains(e.relatedTarget)) box.classList.remove("over"); };
    box.ondrop = e => {
      e.preventDefault();
      clear();
      if (moving) move(moving,role);
      moving = null;
    };
    for (const item of list) {
      const row = el("article","wish");
      row.dataset.id = item.ID;
      row.draggable = !disabled;
      row.ondragstart = e => {
        moving = item;
        e.dataTransfer.setData("text/plain",item.ID);
        e.dataTransfer.effectAllowed = "move";
      };
      row.ondragend = () => { moving = null; clear(); };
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
      row.append(cover(item.Icon,item.Title),description,del,selection);
      cards.append(row);
    }
    board.append(box);
  }
}
