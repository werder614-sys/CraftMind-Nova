import {$,el,feedback,cover,loaders} from "../view.js";
import {message} from "../bridge.js";
import {roles} from "./baskets.js";

const verdict = {
  ok:"Совместим по метаданным", required:"Требуются зависимости", dependency:"Отсутствует зависимость",
  optional:"Опционально", unused:"Неиспользуемая библиотека", game:"Нет версии для Minecraft",
  loader:"Несовместимый загрузчик", unknown:"Недостаточно данных", error:"Ошибка получения данных",
  conflict:"Конфликт", parent:"Отсутствует кор-мод", missing:"Проект не найден", cycle:"Цикл",
  side:"Сторона", deferred:"Отложено", unstable:"Предупреждение"
};

function options(select, values, preferred) {
  select.replaceChildren(...values.map(v => new Option(v,v)));
  if (values.includes(preferred)) select.value = preferred;
}

export function setupBuilder(api, store, actions) {
  const dialog = $("builder"), mc = $("buildMC"), loader = $("buildLoader");
  const version = $("buildVersion"), results = $("verdicts");
  let root, name, busy = false;
  const status = (text,error = false) => feedback("buildStatus",text,error);
  const target = () => ({MC:mc.value,Loader:loader.value,Version:version.value});
  function pending(value, cancelable = false) {
    busy = value;
    for (const control of [mc,loader,version,dialog.querySelector(".close")]) control.disabled = value;
    $("resolve").disabled = value || !version.value;
    $("abortAnalysis").hidden = !value || !cancelable;
    results.inert = value;
  }
  dialog.oncancel = e => { if (busy) e.preventDefault(); };
  $("abortAnalysis").onclick = () => api.cancelAnalysis().catch(e => status(message(e),true));

  async function versions(preferred) {
    pending(true);
    results.replaceChildren();
    version.replaceChildren();
    status("Получаем версии загрузчика…");
    try {
      const ids = await api.loaders(mc.value,loader.value);
      options(version,ids,preferred);
      status(ids.length ? "Проверьте цель. Анализ использует только метаданные Modrinth." : "Нет версий загрузчика. Измените цель.");
    } catch (e) { status(message(e),true); }
    finally { pending(false); }
  }
  mc.onchange = loader.onchange = () => versions();
  version.onchange = () => { results.replaceChildren(); status("Выполните анализ для выбранной цели."); };

  $("analyze").onclick = async () => {
    const mods = store.state.wishes.filter(i => i.Kind === "mod");
    if (!mods.length || mods.some(i => !i.Role)) {
      feedback("searchMessage",mods.length ? "Распределите оставшиеся моды по категориям." : "Добавьте моды в желаемое.",true);
      return;
    }
    root = store.state.libraryRoot;
    name = store.state.active;
    const instance = store.state.instances.find(i => i.Name === name);
    $("builderTitle").textContent = "Анализ и сборка · " + name;
    results.replaceChildren();
    pending(true);
    status("Читаем параметры проекта…");
    dialog.showModal();
    try {
      const previous = await api.target(root,name);
      const game = previous.MC || instance?.MC || "1.21.1";
      options(mc,[...new Set([game,...Array.from($("mc").options,o=>o.value)])],game);
      loader.replaceChildren(...Object.entries(loaders).filter(([id])=>id!=="vanilla").map(([id,title])=>new Option(title,id)));
      loader.value = previous.Loader || (instance?.Loader && instance.Loader!=="vanilla" ? instance.Loader : "fabric");
      await versions(previous.Version || instance?.Version);
    } catch (e) { pending(false); $("resolve").disabled = true; status(message(e),true); }
  };

  async function analyze() {
    pending(true,true);
    results.replaceChildren();
    status("Проверяем версии и связи модов в Modrinth…");
    try {
      const analysis = await api.analyze(root,name,target());
      render(analysis);
    } catch (e) { status(message(e),true); }
    finally { pending(false); }
  }
  $("resolve").onclick = analyze;

  async function decide(item, patch) {
    if (busy) return;
    pending(true);
    status("Сохраняем решение…");
    try {
      const updated = {...item,Choice:{...item.Choice,...patch}};
      const wishes = await api.editWish(root,name,updated);
      store.update({wishes});
      await analyze();
    } catch (e) { pending(false); status(message(e),true); }
  }

  function alternatives(analysis, row, item) {
    const pane = el("details");
    const field = el("input");
    field.placeholder = "Название или функция (необязательно)";
    field.maxLength = 100;
    const find = el("button","quiet","Найти аналоги");
    const line = el("div","search");
    line.append(field,find);
    const list = el("div");
    pane.append(el("summary","","Подобрать альтернативу"),line,
      el("small","","Совпадение по названию или категории не доказывает функциональную эквивалентность."),list);
    find.onclick = async () => {
      pending(true,true);
      results.inert = false;
      for (const control of results.querySelectorAll("button,select,input")) control.disabled = true;
      list.replaceChildren(el("p","","Проверяем кандидатов и их зависимости…"));
      try {
        const options = await api.candidates(analysis.ID,item.ID,field.value);
        list.replaceChildren();
        if (!options.length) list.append(el("p","","Нет подтверждённых версий. Измените запрос или цель."));
        for (const o of options) {
          const entry = el("div","decisions");
          const choose = el("button","quiet","Выбрать");
          const confirm = el("button","solid","Подтвердить замену");
          confirm.hidden = true;
          choose.onclick = () => { confirm.hidden = !confirm.hidden; };
          confirm.onclick = () => decide(item,{Replacement:o.ID,Pin:"",Defer:false});
          entry.append(cover(o.Icon,o.Title),el("strong","",o.Title+" · "+o.Version),
            el("small","",o.Basis+" · Блокировок в сборке: "+o.Blocks+" · Предупреждений: "+o.Warnings),choose,confirm);
          list.append(entry);
        }
      } catch (e) { list.replaceChildren(el("p","block",message(e))); }
      finally {
        pending(false);
        for (const control of results.querySelectorAll("button,select,input")) control.disabled = false;
      }
    };
    row.append(pane);
  }

  function plan(analysis) {
    const r = analysis.Result;
    const panel = el("section","verdict");
    panel.id = "plan";
    const t = r.Target;
    panel.append(el("strong","","План установки · Minecraft "+t.MC+" · "+loaders[t.Loader]+" "+t.Version));
    for (const n of r.Nodes) {
      const source = store.state.wishes.find(i => i.ID===n.Original);
      const label = source && source.ID!==n.ID ? source.Title+" → "+n.Title : n.Title;
      const category = n.Excluded ? "Исключён" : n.Unused ? "Не требуется" : n.Auto ? "Зависимость" : roles[n.Role];
      panel.append(el("p","",[category,label,n.Selected.Number,n.Selected.ID].filter(Boolean).join(" · ")));
      for (const issue of n.Issues || []) {
        if (issue.Level==="warning") panel.append(el("p","warning",issue.Reason+" "+issue.Suggest));
      }
    }
    const destination = el("input");
    destination.id = "destination";
    destination.maxLength = 80;
    destination.value = name.slice(0,68)+" · Игра";
    const label = el("label","","Новая сборка в библиотеке");
    label.htmlFor = destination.id;
    const install = el("button","primary","Подтвердить установку");
    install.id = "confirmBuild";
    install.onclick = () => {
      const value = destination.value.trim();
      if (!value || store.state.instances.some(i=>i.Name===value)) {
        status("Укажите новое имя сборки.",true);
        destination.focus();
        return;
      }
      actions.installCollection(analysis.ID,value);
    };
    panel.append(label,destination,el("p","","Проект сохранится отдельно. Устанавливайте только доверенные моды. Их код получит права вашего пользователя."),install);
    results.append(panel);
  }

  function render(analysis) {
    const r = analysis.Result;
    status("В плане: " + r.Files + " · Блокирующих проблем: " + r.Blocks + " · Предупреждений: " + r.Warnings +
      ". Совместимость по метаданным не гарантирует запуск.",r.Blocks>0);
    const titles = new Map(r.Nodes.map(n=>[n.ID,n.Title]));
    if (!r.Blocks && r.Files) {
      const review = el("button","quiet","Посмотреть план установки");
      review.id = "review";
      review.onclick = () => {
        if (!$("plan")) plan(analysis);
        $("plan").scrollIntoView({block:"start"});
      };
      results.append(review);
    }
    const title = id => titles.get(id) || id;
    for (const n of r.Nodes) {
      const row = el("article","verdict");
      row.dataset.id = n.ID;
      const head = el("div","verdict-head");
      const item = store.state.wishes.find(i => i.ID===n.Original && i.Source==="modrinth");
      const label = item && n.ID!==item.ID ? item.Title+" → "+n.Title : n.Title;
      head.append(cover(n.Icon,n.Title),el("strong","",label),el("small","",
        [n.Auto ? "Зависимость" : roles[n.Role],n.Selected.ID && n.Selected.Number,n.Excluded && "Исключён"].filter(Boolean).join(" · ")));
      row.append(head);
      const required = (n.Edges || []).filter(e=>e.dependency_type==="required");
      if (required.length) row.append(el("p","","Требует · " + required.map(e=>title(e.project_id)+(e.version_id?" @ "+e.version_id:"")).join(", ")));
      for (const issue of n.Issues || []) {
        const p = el("p",issue.Level,[verdict[issue.Code],issue.Related && title(issue.Related),issue.Code==="ok" ? "" : issue.Reason,issue.Suggest].filter(Boolean).join(" · "));
        p.dataset.code = issue.Code;
        row.append(p);
      }
      results.append(row);
      if (!item) continue;
      const decision = item.Choice || {};
      const controls = el("div","decisions");
      const action = (id,text,change) => {
        const button = el("button","quiet",text);
        button.dataset.action = id;
        button.onclick = () => decide(item,change);
        controls.append(button);
      };
      if (!n.Excluded && (n.Options?.length || decision.Pin)) {
        const pin = el("select");
        pin.setAttribute("aria-label","Версия · "+n.Title);
        pin.add(new Option("Автоподбор версии",""));
        for (const v of n.Options || []) pin.add(new Option(v.Number+" · "+v.ID,v.ID));
        pin.value = decision.Pin || "";
        if (pin.selectedIndex<0) pin.add(new Option("Нет версии · "+decision.Pin,decision.Pin,true,true));
        pin.onchange = () => decide(item,{Pin:pin.value});
        controls.append(pin);
      }
      action("exclude",n.Excluded ? "Вернуть" : "Исключить",{Exclude:!n.Excluded,Defer:false});
      if (!n.Excluded) action("defer",decision.Defer ? "Возобновить" : "Отложить",{Defer:!decision.Defer});
      row.append(controls);
      if (decision.Replacement) action("original","Вернуть исходный мод",{Replacement:"",Pin:""});
      if (!n.Excluded && !n.Unused) alternatives(analysis,row,item);
      if (!n.Excluded && (["addon","integration"].includes(item.Role) || decision.Parents?.length)) {
        const links = el("details");
        links.append(el("summary","","Указать необходимые кор-моды"));
        const ids = new Set([...(decision.Parents || []),...r.Nodes.filter(m=>m.Role==="core" && !m.Excluded && m.ID!==n.ID).map(m=>m.ID)]);
        for (const id of ids) {
          const label = el("label"), box = el("input");
          box.type = "checkbox"; box.value = id; box.checked = decision.Parents?.includes(id) || false;
          label.append(box,title(id)); links.append(label);
        }
        const apply = el("button","text-button","Применить связи");
        apply.onclick = () => decide(item,{Parents:[...links.querySelectorAll("input:checked")].map(b=>b.value)});
        links.append(apply); row.append(links);
      }
    }
  }
}
