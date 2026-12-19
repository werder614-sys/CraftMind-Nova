import {projectLink} from "./details.js";
import {$,el,feedback,cover,loaders} from "../view.js";
import {message} from "../bridge.js";
import {roles} from "./baskets.js";

const verdict = {
  pending:"Ожидаются метаданные", ok:"Совместим по метаданным", required:"Требуются зависимости", dependency:"Отсутствует зависимость",
  optional:"Опционально", unused:"Неиспользуемая библиотека", game:"Нет версии для Minecraft",
  loader:"Несовместимый загрузчик", unknown:"Недостаточно данных", error:"Ошибка получения данных",
  conflict:"Конфликт", parent:"Связь с проектом", missing:"Проект не найден", cycle:"Цикл",
  side:"Сторона", deferred:"Отложено", unstable:"Предупреждение"
};

function options(select, values, preferred) {
  select.replaceChildren(...values.map(v => new Option(v,v)));
  if (values.includes(preferred)) select.value = preferred;
}

export function setupBuilder(api, store, actions, wishes) {
  const dialog = $("builder"), mc = $("buildMC"), loader = $("buildLoader");
  const version = $("buildVersion"), results = $("verdicts");
  let root, name, chosen, busy = false;
  const describe = t => "Minecraft "+t.MC+" · "+loaders[t.Loader]+" "+t.Version;
  api.onAnalysis(text => {
    if ($("scanDialog").open) $("scanProgress").textContent=text;
    else if (dialog.open && busy) status(text);
  });
  const status = (text,error = false) => feedback("buildStatus",text,error);
  const target = () => ({MC:mc.value,Loader:loader.value,Version:version.value});
  function pending(value, cancelable = false) {
    busy = value;
    for (const control of [mc,loader,version,$("automatic"),$("manual"),dialog.querySelector(".close")]) control.disabled = value;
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

  function mode(manual) {
    $("manualTools").hidden=!manual;
    $("manual").setAttribute("aria-pressed",String(manual));
    $("automatic").setAttribute("aria-pressed",String(!manual));
  }
  $("analyze").onclick = () => {
    const s = store.state;
    if (!s.editing && !s.wishes.some(i=>i.Kind==="mod")) {
      feedback("searchMessage","Добавьте моды в желаемое.",true);
      return;
    }
    root=s.libraryRoot;
    name=s.active;
    $("builderTitle").textContent = "Анализ и сборка · "+(s.instances.find(i=>i.Name===name)?.DisplayName || name);
    dialog.showModal();
    const current=s.editing?.Current;
    mode(false);
    if (current && current.Loader!=="vanilla") analyze(current);
    else analyze({});
  };
  $("automatic").onclick = () => {mode(false); analyze({});};
  $("manual").onclick = async () => {
    mode(true);
    results.replaceChildren();
    pending(true);
    status("Читаем параметры проекта…");
    const instance=store.state.instances.find(i=>i.Name===name);
    try {
      const previous = store.state.editing?.Current || await api.target(root,name);
      const game = previous.MC || instance?.MC || "1.21.1";
      options(mc,[...new Set([game,...Array.from($("mc").options,o=>o.value)])],game);
      loader.replaceChildren(...Object.entries(loaders).filter(([id])=>id!=="vanilla").map(([id,title])=>new Option(title,id)));
      loader.value = previous.Loader && previous.Loader!=="vanilla" ? previous.Loader : "fabric";
      await versions(previous.Version || instance?.Version);
    } catch (e) { pending(false); $("resolve").disabled = true; status(message(e),true); }
  };
  $("resolve").onclick = () => analyze(target());

  function choices(out) {
    results.replaceChildren();
    const list=out.Choices || [];
    const why=out.NoCommonCore ? "Для всех кор-модов общей конфигурации не найдено. " : "";
    const counts="Проверено пар "+out.Checked+"/"+out.Discovered+" · отклонено "+out.Rejected+" · без данных "+(out.Unchecked||0)+" · повторно использовано решений "+(out.Reused||0)+". ";
    status(counts+(out.Partial?"Неполный анализ. Оптимум не установлен. ":"")+why+"Метаданные не гарантируют запуск. Точные ограничения загрузчика могут отсутствовать.",out.Partial||!list.length||out.NoCommonCore);
    if(out.Partial) retryMetadata({});
    if(out.Notices?.length){
      const notes=el("details");
      notes.append(el("summary","","Отклонённые пары и замечания · "+out.Notices.length));
      for(const text of out.Notices) notes.append(el("p","warning",text));
      results.append(notes);
    }
    for (const [j,a] of list.entries()) {
      const r=a.Result;
      const row=el("section","verdict");
      const unknown=Object.values(a.Pending || {}).reduce((sum,n)=>sum+n,0);
      const recommended=!r.Incomplete && !out.Partial && !out.NoCommonCore && j===0 && (a.Count>0 || a.CoreCoverage>0);
      row.classList.toggle("recommended",recommended);
      row.append(el("strong","",(recommended ? "Рекомендуемая · " : r.Incomplete?"Предварительно · ":(a.Supported?.core||0)<(a.Total?.core||0)?"Компромисс · ":"")+describe(r.Target)),
        el("p","","Поддерживается "+a.Count+" из "+a.All+" · Блокировок: "+r.Blocks+" · Предупреждений: "+r.Warnings),
        el("p","",Object.entries(roles).map(([k,v])=>v+" "+(a.Supported?.[k]||0)+"/"+(a.Total?.[k]||0)+(a.Pending?.[k]?" (нет данных "+a.Pending[k]+")":"")).join(" · ")));
      if (a.CoreCoverage>(a.Supported?.core||0))
        row.append(el("p","warning","Без второстепенных модов поддерживается кор-модов: "+a.CoreCoverage+". Для установки решите конфликты ниже."));
      row.append(el("p","","Нет данных "+unknown+" · не вошло "+(a.All-a.Count-unknown)+" · замен "+(r.Proposals?.length||0)+" · "+(r.Incomplete?"неполные данные":r.Blocks?"требуются решения":"проверено по метаданным")));
      for(const p of r.Proposals||[]) row.append(el("p","warning",p.From+" → "+p.Title+" · "+p.Basis));
      const auto=r.Nodes.filter(n=>n.Auto&&n.Selected.ID&&!n.Issues?.some(i=>i.Level==="block")).map(n=>n.Title);
      row.append(el("p","","Автозависимости ("+auto.length+") · "+(auto.join(", ")||"—")));
      const detail=el("details");
      detail.append(el("summary","","Состав и причины исключений"));
      detail.ontoggle=()=>{
        if(!detail.open||detail.childElementCount>1)return;
        const names=new Map(r.Nodes.map(n=>[n.ID,n.Title]));
        const original=r.Nodes.filter(n=>!n.Auto&&n.ID===n.Original&&!n.Excluded&&!n.Unused&&!n.Issues?.some(i=>i.Level==="block"));
        detail.append(el("p","","Исходные моды · "+(original.map(n=>n.Title).join(", ")||"—")));
        for(const n of r.Nodes){
          const issues=(n.Issues || []).filter(i=>i.Level==="block").map(i=>i.Reason+(i.Related?" · "+(names.get(i.Related)||i.Related):""));
          if(n.Excluded||n.Unused||issues.length){
            const line=el("p",issues.length?"block":"");
            const link=el("strong","",n.Title);
            projectLink(link,n.ID);
            line.append(link," · "+(n.Excluded?"Исключён":n.Unused?"Не требуется":issues.join(" ")));
            detail.append(line);
          }
        }
      };
      row.append(detail);
      const use=el("button","quiet","Выбрать и изучить");
      use.onclick=()=>{
        results.replaceChildren();
        const back=el("button","text-button","← Все конфигурации");
        back.onclick=()=>choices(out);
        results.append(back);
        render(a);
        dialog.scrollTop=0;
      };
      row.append(use);
      results.append(row);
    }
    dialog.scrollTop=0;
  }
  function retryMetadata(t) {
    const retry=el("button","quiet","Повторить запрос недостающих данных");
    retry.onclick=()=>analyze(t);
    results.append(retry);
  }
  async function analyze(t) {
    pending(true,true);
    results.replaceChildren();
    status("Проверяем версии и связи модов в Modrinth…");
    const {editing,wishes}=store.state;
    try {
      const out=await api.analyze(root,name,t,editing?.ID || "",editing?wishes:[]);
      if (t.MC && out.Choices?.length) render(out.Choices[0]);
      else choices(out);
    } catch(e) {status("Анализ не завершён. "+message(e),true);}
    finally {pending(false);}
  }
  async function decide(item, patch, global=false) {
    if (busy) return;
    pending(true);
    status("Сохраняем решение…");
    try {
      await wishes({...item,Choice:{...item.Choice,...patch}},false,true);
      if (store.state.wishError) {status(store.state.wishError,true);return;}
      if(global) mode(false);
      await analyze(global?{}:chosen);
    } finally {pending(false);}
  }

  function alternatives(analysis, row, item) {
    const pane = el("details");
    const field = el("input");
    field.placeholder = "Название или функция (необязательно)";
    field.maxLength = 100;
    const find = el("button","quiet","Найти аналоги");
    const line = el("div","search");
    const scope=el("select");
    scope.add(new Option("Текущая конфигурация","local"));
    scope.add(new Option("Все загрузчики и версии","global"));
    line.append(field,scope,find);
    const list = el("div");
    pane.append(el("summary","","Подобрать альтернативу"),line,
      el("small","","Совпадение по названию или категории не доказывает функциональную эквивалентность."),list);
    find.onclick = async () => {
      pending(true,true);
      results.inert = false;
      const available = [...results.querySelectorAll("button:enabled,select:enabled,input:enabled")];
      for (const control of available) control.disabled = true;
      list.replaceChildren(el("p","","Проверяем кандидатов и их зависимости…"));
      try {
        const global=scope.value==="global";
        const options = await api.candidates(analysis.ID,item.ID,field.value,global);
        list.replaceChildren();
        if (!options.length) list.append(el("p","","Нет подтверждённых версий. Измените запрос или цель."));
        for (const o of options) {
          const entry = el("div","decisions");
          const choose = el("button","quiet","Выбрать");
          const confirm = el("button","solid","Подтвердить замену");
          confirm.hidden = true;
          choose.onclick = () => { confirm.hidden = !confirm.hidden; };
          if(global) confirm.textContent="Подтвердить и повторить глобальный анализ";
          confirm.onclick = () => decide(item,{Replacement:o.ID,Pin:"",Defer:false},global);
          entry.append(projectLink(cover(o.Icon,o.Title),o.ID),projectLink(el("strong","",o.Title+" · "+o.Version),o.ID),
            el("small","",o.Basis+(global?" · требуется пересчёт сборки":" · Блокировок в сборке: "+o.Blocks+" · Предупреждений: "+o.Warnings)),choose,confirm);
          list.append(entry);
        }
      } catch (e) { list.replaceChildren(el("p","block",message(e))); }
      finally {
        pending(false);
        for (const control of available) control.disabled = false;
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
    if (analysis.Changes) {
      const c=analysis.Changes;
      for (const [key,label] of Object.entries({Add:"Добавить",Remove:"Убрать",Update:"Обновить",Required:"Новые зависимости",Unused:"Убрать лишние зависимости",Preserve:"Сохранить без проверки",Conflicts:"Конфликты"}))
        panel.append(el("p",key==="Conflicts"&&c[key]?.length?"block":"",label+" · "+(c[key]?.join(", ")||"—")));
      const apply=el("button","primary","Подтвердить пересборку");
      apply.id="confirmBuild";
      function consent(needed,text) {
        const box=el("input");
        box.type="checkbox";
        if (needed) {
          const label=el("label");
          label.append(box,text);
          panel.append(label);
        }
        return box;
      }
      if(c.TargetChanged) panel.append(el("p","warning","Смена Minecraft или загрузчика может повредить миры или нарушить совместимость настроек."));
      const target=consent(c.TargetChanged,"Разрешаю смену конфигурации с "+describe(c.Before)+" на "+describe(t));
      const external=consent(c.External?.length,"Разрешаю заменить или убрать файлы вне манифеста: "+c.External?.join(", "));
      const copy=consent(c.TargetChanged,"Создать отдельную копию и оставить исходную сборку без изменений");
      const copyName=el("input");
      copyName.value=name.slice(0,65)+" · Копия";
      copyName.maxLength=80;
      copyName.hidden=true;
      panel.append(copyName);
      const validate=()=>{
        copyName.hidden=!copy.checked;
        apply.disabled=Boolean(copy.checked&&(!copyName.value.trim()||copyName.value.trim()===name)||c.Conflicts?.length || c.TargetChanged&&!target.checked || c.External?.length&&!external.checked);};
      copy.onchange=copyName.oninput=external.onchange=target.onchange=validate;
      validate();
      apply.onclick=()=>actions.installCollection(analysis.ID,copy.checked?copyName.value.trim():name,target.checked,external.checked);
      panel.append(el("p","","Копия изменяемых файлов останется в backups/"+name+". Перед пересборкой закройте игру."),apply);
      results.append(panel);
      return;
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
    chosen=r.Target;
    results.append(el("h3","",describe(chosen)));
    if (r.Incomplete) retryMetadata(r.Target);
    if (analysis.Changes && r.Blocks) {
      const alt=el("button","quiet","Подобрать другие конфигурации");
      alt.onclick=()=>$("automatic").click();
      results.append(alt);
    }
    status("В плане: " + r.Files + " · Блокирующих проблем: " + r.Blocks + " · Предупреждений: " + r.Warnings +
      ". Совместимость по метаданным не гарантирует запуск.",r.Blocks>0);
    const titles = new Map(r.Nodes.map(n=>[n.ID,n.Title]));
    if (r.Proposals?.length) {
      results.append(el("p","warning","Эквивалентность замен не гарантирована. После подтверждения каждого решения состав будет пересчитан."));
      for(const p of r.Proposals){
        const source=store.state.wishes.find(i=>i.ID===p.Original);
        const confirm=el("button","quiet","Подтвердить "+p.From+" → "+p.Title+" · "+p.Basis);
        confirm.onclick=()=>decide(source,{Replacement:p.ID,Pin:"",Defer:false},r.Proposals.length>1);
        results.append(confirm);
      }
    } else if (!r.Blocks && (r.Files || analysis.Changes)) {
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
      projectLink(head.firstElementChild,n.ID);
      projectLink(head.querySelector("strong"),n.ID);
      row.append(head);
      const required = (n.Edges || []).filter(e=>e.dependency_type==="required");
      if (required.length) row.append(el("p","","Требует · " + required.map(e=>title(e.project_id)+(e.version_id?" @ "+e.version_id:"")).join(", ")));
      for (const issue of n.Issues || []) {
        const p = el("p",issue.Level,[verdict[issue.Code],issue.Related && title(issue.Related),issue.Code==="ok" ? "" : issue.Reason,issue.Suggest].filter(Boolean).join(" · "));
        p.dataset.code = issue.Code;
        row.append(p);
      }
      results.append(row);
      if(n.RequiredBy?.length) row.append(el("p","","Нужен для · "+n.RequiredBy.map(title).join(", ")));
      if (!item || r.Proposals?.length) continue;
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
      if(!n.Excluded&&n.Role==="library"&&(n.Unused||decision.Keep)) action("keep",decision.Keep?"По необходимости":"Включить вручную",{Keep:!decision.Keep});
      action("exclude",n.Excluded ? "Вернуть" : "Исключить",{Exclude:!n.Excluded,Defer:false});
      if (!n.Excluded) action("defer",decision.Defer ? "Возобновить" : "Отложить",{Defer:!decision.Defer});
      row.append(controls);
      if (decision.Replacement) action("original","Вернуть исходный мод",{Replacement:"",Pin:""});
      if (!n.Excluded && !n.Unused) alternatives(analysis,row,item);
      if (!n.Excluded && (["addon","integration"].includes(item.Role) || decision.Parents?.length)) {
        const links = el("details");
        links.append(el("summary","","Указать необходимые проекты"));
        const ids = new Set([...(decision.Parents || []),...r.Nodes.filter(m=>!m.Auto && !m.Excluded && m.ID!==n.ID).map(m=>m.ID)]);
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
