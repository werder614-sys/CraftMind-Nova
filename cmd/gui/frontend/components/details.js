import {$,el,feedback,cover,numbers} from "../view.js";
import {message} from "../bridge.js";

export function projectLink(node,id) {
  node.dataset.project=id;
  node.tabIndex=0;
  node.setAttribute("role","button");
  node.onkeydown=e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();node.click();}};
  return node;
}

const side={required:"обязателен",optional:"поддерживается",unsupported:"не поддерживается",unknown:"неизвестно"};
const kinds={required:"Обязательная",optional:"Опциональная",incompatible:"Несовместимость",embedded:"Встроенная"};
const tags=new Set("p br hr h1 h2 h3 h4 h5 h6 pre code li ol ul del em strong blockquote table thead tbody tr th td a img".split(" "));

export function safeURL(address,image=false) {
  try {
    const url=new URL(address);
    return url.protocol==="https:" && !url.username && !url.password && (!image||url.host==="cdn.modrinth.com") ? url.href : "";
  } catch {return "";}
}

export function setupDetails(api,store,wishes) {
  const dialog=$("projectDialog"), body=$("projectBody");
  let stack=[], frame, origin;
  function external(address) {
    const url=safeURL(address);
    if(url) api.external(url);
  }
  function picture(url,caption) {
    const img=el("img");
    img.loading="lazy";
    img.referrerPolicy="no-referrer";
    img.alt=caption || "";
    img.src=url;
    img.onclick=()=>{
      $("largeImage").src=url;
      $("largeImage").alt=img.alt;
      $("lightbox").showModal();
    };
    return img;
  }
  function markdown(parts) {
    const doc=el("div","markdown");
    const levels=[doc];
    for(const p of parts || []) {
      const parent=levels[p.Depth];
      if(!parent) continue;
      if (!p.Tag) {parent.append(document.createTextNode(p.Text));continue;}
      if (!tags.has(p.Tag)) continue;
      const url=safeURL(p.URL,p.Tag==="img");
      if(p.Tag==="img") {
        if(url)parent.append(picture(url,p.Text));
        else parent.append(p.Text);
        continue;
      }
      const node=el(p.Tag);
      if(p.Tag==="a" && url) {
        node.tabIndex=0;
        node.setAttribute("role","link");
        node.onkeydown=e=>{if(e.key==="Enter")external(url);};
        node.onclick=e=>{e.preventDefault();external(url);};
        node.onauxclick=e=>e.preventDefault();
      }
      parent.append(node);
      levels[p.Depth+1]=node;
    }
    return doc;
  }
  function wishlistButton(f) {
    const item=f.details.Item;
    const present=store.state.wishes.find(i=>i.ID===item.ID&&i.Source===item.Source);
    f.action.textContent=present?"Убрать из желаемого":"Добавить в желаемое";
    f.action.disabled=!store.state.active||store.state.loadingWishes||store.state.savingWish;
    f.action.onclick=async()=>{
      f.action.disabled=true;
      await wishes(present || item,Boolean(present));
      f.notice.textContent=store.state.wishError || (present?"Убрано из списка":"Добавлено без установки");
      wishlistButton(f);
    };
  }
  function versions(f,vs,tab,pane) {
    if(!vs.length){pane.append("Нет опубликованных версий.");return;}
    const pick=el("select");
    pick.setAttribute("aria-label","Версия мода");
    for(const v of vs)pick.add(new Option([v.Number,v.Type,v.Date.slice(0,10),(v.Loaders||[]).join(", "),(v.Games||[]).join(", ")].join(" · "),v.ID));
    if (vs.some(v=>v.ID===f.pin))pick.value=f.pin;
    const info=el("section","verdict");
    pane.append(pick,info);
    pick.onchange=async()=>{
      const v=vs[pick.selectedIndex];
      f.pin=v.ID;
      info.replaceChildren(el("strong","",v.Number+" · "+v.Type+" · "+v.Date.slice(0,10)),
        el("p","","Minecraft · "+(v.Games||[]).join(", ")), el("p","","Загрузчики · "+(v.Loaders||[]).join(", ")));
      if(tab==="Версии"){
        const log=el("div","markdown","Загрузка изменений…");
        info.append(log);
        try {
          const notes=await api.notes(f.details.Item.ID,v.ID);
          log.replaceChildren(notes?.length?markdown(notes):"Изменения не опубликованы.");
        } catch(e){log.textContent=message(e);}
        return;
      }
      if(!v.Dependencies?.length)info.append(el("p","","Зависимости не заявлены для этой версии."));
      for(const d of v.Dependencies || []) {
        const row=el("p");
        row.append((kinds[d.dependency_type]||"Неизвестный тип")+" · ");
        if(d.project_id||d.version_id) {
          const link=el("button","text-button",[d.project_id,d.version_id].filter(Boolean).join(" @ "));
          link.onclick=()=>open(d.project_id||"",d.version_id||"");
          row.append(link);
        } else row.append("Проект не указан");
        info.append(row);
      }
    };
    pick.onchange();
  }
  async function tab(f,title) {
    const d=f.details;
    for(const b of f.tabs.children)b.setAttribute("aria-pressed",String(b.textContent===title));
    // Replace the pane itself so a stale async response cannot change the active tab.
    const pane=el("section","detailPane");
    f.pane.replaceWith(pane);
    f.pane=pane;
    if(title==="Описание")pane.append(markdown(d.Description));
    else if(title==="Галерея"){
      if(!d.Gallery?.length)pane.append("У проекта нет изображений.");
      for(const p of d.Gallery||[])if(safeURL(p.URL,true))pane.append(picture(p.URL,p.Title),el("p","",p.Description||p.Title));
    } else {
      pane.textContent="Получаем версии…";
      try {
        f.request ||= api.editions(d.Item.ID);
        const vs=await f.request;
        pane.replaceChildren();
        versions(f,vs||[],title,pane);
      } catch(e){f.request=null;pane.textContent=message(e);}
    }
  }
  async function open(id,pin="") {
    if(dialog.open){
      frame.top=dialog.scrollTop;
      stack.push(frame);
    }else{
      origin={top:$("app").scrollTop,builder:$("builder").scrollTop,wishes:store.state.wishes};
      dialog.showModal();
    }
    const f=frame={element:el("section"),pin};
    f.element.textContent="Загружаем проект Modrinth…";
    body.replaceChildren(f.element);
    dialog.scrollTop=0;
    try {
      const d=f.details=await api.details(id,pin);
      if(f!==frame)return;
      const i=d.Item,head=el("div","result-top");
      const title=el("div");
      title.append(el("h2","",i.Title),el("small","",i.Author+" · "+numbers.format(i.Downloads)+" загрузок"));
      head.append(cover(i.Icon,i.Title),title);
      const support=el("details");
      support.append(el("summary","","Minecraft · "+(d.Games?.length||0)+" версий · "+(d.Loaders || []).join(", ")),
        el("p","",(d.Games||[]).join(", ")));
      f.action=el("button","solid");
      f.notice=el("p","feedback");
      wishlistButton(f);
      const tools=el("div","decisions"),original=el("button","quiet","Открыть на Modrinth");
      original.onclick=()=>external("https://modrinth.com/mod/"+encodeURIComponent(i.ID));
      tools.append(f.action,original);
      f.tabs=el("div","segmented");
      f.pane=el("section");
      for(const name of ["Описание","Галерея","Версии","Зависимости"]) {
        const b=el("button","",name);
        b.onclick=()=>tab(f,name);
        f.tabs.append(b);
      }
      f.element.replaceChildren(head,el("p","",i.Description),el("p","meta",(d.Categories||[]).join(" · ")),
        el("p","","Клиент · "+(side[d.Client]||"неизвестно")+" / Сервер · "+(side[d.Server]||"неизвестно")),
        support,tools,f.notice,f.tabs,f.pane);
      tab(f,"Описание");
    }catch(e){f.element.textContent=message(e);}
  }
  function back(){
    if(!stack.length){dialog.close();return;}
    frame=stack.pop();
    body.replaceChildren(frame.element);
    if(frame.details)wishlistButton(frame);
    dialog.scrollTop=frame.top;
  }
  $("backProject").onclick=back;
  dialog.oncancel=e=>{e.preventDefault();back();};
  dialog.onclose=()=>{
    stack=[];frame=null;body.replaceChildren();
    $("app").scrollTop=origin.top;
    if($("builder").open) {
      if(origin.wishes!==store.state.wishes) {
        $("verdicts").replaceChildren();
        feedback("buildStatus","Состав изменился. Повторите анализ перед установкой.");
      } else $("builder").scrollTop=origin.builder;
    }
  };
  document.addEventListener("click",e=>{
    const node=e.target.closest("[data-project]");
    if(node && !node.closest("[inert]"))open(node.dataset.project);
  });
}
