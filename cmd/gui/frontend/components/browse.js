import {setupDetails,projectLink} from "./details.js";
import {setupBuilder} from "./builder.js";
import {baskets} from "./baskets.js";
import {$, el, feedback, cover, numbers, values, controls} from "../view.js";
import {message} from "../bridge.js";
import {locked} from "../store.js";

const types = {
  mod: ["модов", {optimization:"Оптимизация",utility:"Утилиты",adventure:"Приключения",technology:"Технологии",decoration:"Декор",library:"Библиотеки",magic:"Магия"}],
  modpack: ["модпаков", {optimization:"Оптимизация",adventure:"Приключения",lightweight:"Лёгкие",multiplayer:"Сетевая игра",quests:"Квесты",technology:"Технологии"}],
  resourcepack: ["ресурспаков", {realistic:"Реализм",simplistic:"Минимализм",themed:"Тематические",gui:"Интерфейс",audio:"Звук"}],
  shader: ["шейдеров", {realistic:"Реализм",cartoon:"Мультяшные",fantasy:"Фэнтези",vanilla:"Vanilla",potato:"Слабые ПК"}]
};
const disabledForAnalysis = s => locked(s) || s.savingWish || s.loadingWishes || !s.active;
const providers = {modrinth:"Modrinth",curseforge:"CurseForge"};
export const includesItem = (items, item) => items.some(i => i.Source === item.Source && i.ID === item.ID);

export function setupBrowse(api, store, actions) {
  let searched = false;
  setupBuilder(api, store, actions, wishes);
  setupDetails(api,store,wishes);
  function categories() {
    const kind = store.state.kind;
    $("query").placeholder = "Поиск " + types[kind][0];
    const cf = $("source").value === "curseforge";
    $("category").replaceChildren(new Option("Все категории",""),
      ...Object.entries(cf ? {} : types[kind][1]).map(([id,name]) => new Option(name,id)));
    $("category").disabled = cf;
    $("loaderFilter").disabled = !["mod","modpack"].includes(kind);
    if ($("loaderFilter").disabled) $("loaderFilter").value = "";
    for (const b of $("kinds").children) b.setAttribute("aria-pressed", String(b.dataset.kind === kind));
  }

  async function search(offset = 0) {
    const current = store.query("search");
    const q = {Text:$("query").value.trim(), Kind:store.state.kind, Source:$("source").value,
      MC:$("gameFilter").value, Loader:$("loaderFilter").value, Category:$("category").value, Sort:$("sort").value, Offset:offset};
    searched = true;
    store.update({searching:true, results:[], total:0, offset, searchError:""});
    try {
      const page = await api.search(q);
      if (current()) store.update({results:page.Items || [],total:page.Total,searching:false});
    } catch (e) {
      if (current()) store.update({searching:false, searchError:message(e)});
    }
  }

  async function wishes(item, remove = false, edit = false) {
    const {libraryRoot, active} = store.state;
    if (store.state.editing) {
      if (!item || item.Kind!=="mod") return;
      const list = [...store.state.wishes];
      const index = list.findIndex(i=>i.ID===item.ID && i.Source===item.Source);
      if (remove && index>=0) list.splice(index,1);
      else if (edit && index>=0) list[index] = item;
      else if (!remove && index<0) list.push(item);
      store.update({wishes:list});
      return;
    }
    const current = store.query("wishes");
    if (!active) {
      store.update({wishes:[], loadingWishes:false, savingWish:false, wishError:""});
      return;
    }
    store.update(item ? {savingWish:true, wishError:""} : {wishes:[], loadingWishes:true, savingWish:false, wishError:""});
    try {
      const list = edit ? await api.editWish(libraryRoot,active,item) : item ? await api.changeWishlist(libraryRoot,active,item,remove) : await api.wishlist(libraryRoot,active);
      if (current()) store.update({wishes:list || []});
    } catch (e) {
      if (current()) store.update({wishError:message(e)});
    } finally { if (current()) store.update({loadingWishes:false, savingWish:false}); }
  }

  async function showPack(item) {
    const current = store.query("pack");
    $("packTitle").textContent = item.Title;
    $("packName").value = item.Title.replace(/[\\/:*?"<>|]/g,"-").slice(0,80).trim();
    $("release").replaceChildren(new Option("Получаем версии…",""));
    feedback("packMessage");
    controls(store.state);
    $("packDialog").showModal();
    $("installPack").onclick = () => actions.installPack({Root:values().Root,Name:$("packName").value.trim(),
      Item:item,ReleaseID:$("release").value,JavaPath:values().JavaPath});
    try {
      const versions = await api.releases(item.ID,store.state.showWishes ? "" : $("gameFilter").value,
        store.state.showWishes ? "" : $("loaderFilter").value);
      if (!current()) return;
      $("release").replaceChildren(...versions.map(v => new Option([v.Number,v.MC,v.Loader,v.Type].join(" · "),v.ID)));
      const preferred = versions.find(v => v.Type === "release");
      if (preferred) $("release").value = preferred.ID;
      if (!versions.length) feedback("packMessage","Нет подходящих архивов .mrpack. Измените фильтры.",true);
    } catch (e) { if (current()) feedback("packMessage",message(e),true); }
    finally { if (current()) controls(store.state); }
  }
  $("packName").oninput = $("release").onchange = () => controls(store.state);

  function render(s) {
    const wish = s.showWishes;
    $("browseTitle").textContent = wish ? "Желаемое" : "Обзор";
    $("target").textContent = s.active ? (s.editing ? "Пересборка · " : "Для сборки · ") + (s.instances.find(i=>i.Name===s.active)?.DisplayName || s.active) : "Сборка не выбрана";
    $("working").hidden = !s.editing;
    if (s.editing) $("working").textContent = "Рабочий список до выхода в библиотеку. Изменения применятся после подтверждения." +
      (s.editing.Unknown?.length ? " Файлы вне анализа останутся на месте: "+s.editing.Unknown.join(", ") : "");
    $("wishCount").textContent = s.loadingWishes ? "…" : s.wishes.length;
    $("wishLabel").textContent = wish ? "К каталогу" : "Желаемое";
    $("wishTab").disabled = !s.active && !wish;
    $("filters").hidden = wish;
    const list = wish ? s.wishes : s.results;
    const error = s.wishError || (!wish && s.searchError);
    const loading = wish ? s.loadingWishes : s.searching;
    feedback("searchMessage",error || (loading ? "Загрузка…" : wish ?
      (s.editing ? "В рабочем списке · "+list.length : list.length ? "Сохранено без установки · " + list.length : "Здесь появятся выбранные проекты из каталога.") :
      (!s.active ? "Создайте или выберите сборку в библиотеке, чтобы сохранять желаемое." :
        list.length ? "Найдено · " + numbers.format(s.total) : "Ничего не найдено. Измените фильтры.")),Boolean(error));
    $("results").replaceChildren();
    $("analyze").hidden = !wish;
    $("analyze").disabled = disabledForAnalysis(s);
    baskets(wish ? list : [], s.savingWish || s.loadingWishes || locked(s), i => wishes(i,false,true), i => wishes(i,true));
    for (const item of list) {
      if (wish && item.Kind === "mod") continue;
      const card = el("article","result");
      const top = el("div","result-top");
      const info = el("div");
      const title = el("strong","",item.Title);
      title.title = item.Title;
      info.append(title,el("small","",item.Author || "—"));
      const icon=cover(item.Icon,item.Title);
      if (item.Kind==="mod" && item.Source==="modrinth") {
        projectLink(icon,item.ID);
        projectLink(title,item.ID);
      }
      top.append(icon,info);
      const meta = el("div","meta");
      meta.append(el("span","",providers[item.Source]),el("span","",numbers.format(item.Downloads)+" загрузок"));
      const tools = el("div","result-actions");
      const has = includesItem(s.wishes,item);
      const button = el("button","quiet",wish ? "Убрать из желаемого" : has ? "✓ В желаемом" : "Добавить в желаемое");
      button.disabled = (s.editing && item.Kind!=="mod") || !s.active || s.savingWish || s.loadingWishes || (!wish && has);
      button.onclick = () => wishes(item,wish);
      if (item.Kind === "modpack" && item.Source === "modrinth") {
        const install = el("button","solid","Установить");
        install.onclick = () => showPack(item);
        install.disabled = locked(s) || Boolean(s.editing);
        tools.append(install);
      }
      tools.append(button);
      card.append(top,el("p","summary-text",item.Description),meta,tools);
      $("results").append(card);
    }
    $("pages").hidden = wish || s.total<=12;
    $("pageNo").textContent = Math.floor(s.offset/12)+1+" / "+Math.ceil(s.total/12);
    $("prev").disabled = s.offset===0;
    $("next").disabled = s.offset+12>=s.total || s.offset>=9890;
  }
  $("wishTab").onclick = () => {store.update({showWishes:!store.state.showWishes});$("app").scrollTop=0;};
  $("navLibrary").onclick = () => store.update({page:"library",editing:null});
  $("navBrowse").onclick = () => {
    store.update({page:"browse",showWishes:false});
    if (!searched) search();
  };
  $("searchForm").onsubmit = e => {e.preventDefault();search();};
  for (const b of $("kinds").children) b.onclick = () => {
    store.update({kind:b.dataset.kind});
    $("query").value = "";
    categories();
    search();
  };
  for (const id of ["gameFilter","loaderFilter","category","source","sort"]) $(id).onchange = () => {
    if (id==="source") categories();
    search();
  };
  for (const id of ["prev","next"]) $(id).onclick = () => {
    search(store.state.offset + (id==="next" ? 12 : -12));
    $("app").scrollTop = 0;
  };
  categories();
  store.subscribe((state,last) => {
    if (state.page !== last.page) {
      const browsing = state.page === "browse";
      $("library").hidden = browsing;
      $("browse").hidden = !browsing;
      $("navLibrary").setAttribute("aria-current",browsing ? "false":"page");
      $("navBrowse").setAttribute("aria-current",browsing ? "page":"false");
      $("app").scrollTop = 0;
    }
    if (!state.editing && (state.active !== last.active || state.libraryRoot !== last.libraryRoot || last.editing)) {
      wishes();
      return;
    }
    if (state.page==="browse" && (locked(state)!==locked(last) ||
      ["page","wishes","showWishes","savingWish","loadingWishes","wishError","searching","results","searchError"].some(k => state[k]!==last[k]))) render(state);
  });
}
