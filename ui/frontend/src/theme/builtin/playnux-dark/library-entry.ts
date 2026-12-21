import { setConnection } from "./host";
import { state } from "./state";
import { reloadAll, loadGames, setViewMode, closeDrawer, openDrawer, hideGame, updateFilterButtons, updateSectionTitle, renderLibrary, openLibraryRowMenu } from "./library-screen";
import { configureDetailsSidebar, configureGridCards } from "./library-layout";
import { gameGrid, detailsView, sidebarToggle, sourceFilter, gridZoom } from "./elements";
import { startBigPicture, stopBigPicture, enterBigPicture } from "./big-picture/bp-entry";
let activeSurface = "library";
interface DownloadProgressView {
 active:boolean;label:string;item:string;total:number;finished:number;failures:number;error?:string;
}
function renderDownloadProgress(progress: DownloadProgressView | undefined): void {
 const panel=document.getElementById("background-downloads") as (HTMLDivElement & {lastTotal?:number;dismissed?:boolean;wasActive?:boolean})|null;
 if(!panel||!progress)return;
 const bar=panel.querySelector<HTMLProgressElement>("progress");
 const status=panel.querySelector<HTMLElement>("[role=status]");
 const dismiss=panel.querySelector<HTMLButtonElement>("button");
 if(!bar||!status||!dismiss)return;
 if(progress.active&&(!panel.wasActive||panel.lastTotal!==progress.total))panel.dismissed=false;
 panel.wasActive=progress.active;panel.lastTotal=progress.total;
 const total=Math.max(0,progress.total||0);
 const finished=Math.min(total,Math.max(0,progress.finished||0));
 status.textContent=progress.active
  ? `${progress.label||"Downloads"} · ${finished+(progress.item?1:0)} of ${total}${progress.item?` · ${progress.item}`:""}`
  : `${progress.label||"Downloads"} finished · ${finished} of ${total}${progress.failures?` · ${progress.failures} failed`:""}`;
 bar.max=Math.max(total,1);bar.value=finished;bar.hidden=total===0;
 panel.title=progress.error||status.textContent;
 panel.classList.toggle("has-errors",progress.failures>0);
 panel.classList.toggle("is-complete",!progress.active);
 panel.hidden=panel.dismissed===true||total===0;
 dismiss.onclick=()=>{panel.dismissed=true;panel.hidden=true;};
}

const connection = window.PlaynuxTheme.bridge.connect({
 ownsBigPictureControls: true,
 ownsLibraryControls: true,
 onOpen: () => void reloadAll(false),
 onLibraryChanged: () => void reloadAll(false),
 onGamesUpdated: (changed) => { const updates=new Map(changed.map(g=>[g.id,g])); state.visibleGames=state.visibleGames.map(g=>{const u=updates.get(g.id);return u?({...g,...u,plugin_id:u.pluginId,cover_image:u.cover,background_image:u.background,logo_image:u.logo,is_installed:u.installed} as typeof g):g;}); renderLibrary(); },
 onState: (next) => {
  const badge=document.getElementById("notifications-count");
  if(badge){const count=Number((next as typeof next & {notificationCount?:number}).notificationCount)||0;badge.textContent=count>99?"99+":String(count);badge.hidden=count===0;}
  renderDownloadProgress(next.downloadProgress);
  if(activeSurface===next.surface)return; activeSurface=next.surface; const root=document.getElementById("big-picture"); if(next.surface==="big-picture" && root) void startBigPicture(root); else stopBigPicture();
 },
});
setConnection(connection);
configureDetailsSidebar(detailsView, sidebarToggle, () => { state.viewMode = "details"; });
configureGridCards(gameGrid);
const search=document.getElementById("search") as HTMLInputElement|null;
search?.addEventListener("input",()=>{state.searchQuery=search.value;void loadGames(state.activeFilter,state.searchQuery);});
document.querySelectorAll<HTMLButtonElement>(".view-mode").forEach(b=>b.addEventListener("click",()=>setViewMode(b.dataset.viewMode==="grid"?"grid":"details")));
document.querySelectorAll<HTMLButtonElement>("[data-filter]").forEach(b=>b.addEventListener("click",()=>{state.activeFilter=b.dataset.filter||"all";void loadGames(state.activeFilter,state.searchQuery);}));
const sort=document.getElementById("grid-sort") as HTMLSelectElement|null;
sort?.addEventListener("change",()=>{void loadGames(state.activeFilter,state.searchQuery);});
sourceFilter?.addEventListener("change",()=>{void loadGames(state.activeFilter,state.searchQuery);});
gridZoom?.addEventListener("input",()=>document.documentElement.style.setProperty("--card-min",`${gridZoom.value}px`));
for(const id of ["details-installed","details-favorites"]){document.getElementById(id)?.addEventListener("click",()=>{const next=id==="details-installed"?"installed":"favorites";state.activeFilter=state.activeFilter===next?"all":next;state.searchQuery="";if(search)search.value="";updateFilterButtons();updateSectionTitle();void loadGames(state.activeFilter,"");});}
document.getElementById("details-sort")?.addEventListener("click",()=>{if(!sort)return;sort.selectedIndex=(sort.selectedIndex+1)%sort.options.length;sort.dispatchEvent(new Event("change"));});
gameGrid.addEventListener("focusin",event=>{const card=(event.target as HTMLElement).closest("playnux-game-card") as HTMLElement|null;if(!card)return;for(const item of gameGrid.querySelectorAll("playnux-game-card"))item.classList.toggle("is-selected",item===card);state.selectedGridId=(card as HTMLElement & {game?:{id:string}}).game?.id||"";});
gameGrid.addEventListener("keydown",event=>{
 if(!["ArrowLeft","ArrowRight","ArrowUp","ArrowDown"].includes(event.key))return;
 const cards=[...gameGrid.querySelectorAll<HTMLElement>("playnux-game-card")];
 const current=cards.findIndex(card=>card.contains(document.activeElement));if(current<0)return;
 const columns=Math.max(1,getComputedStyle(gameGrid).gridTemplateColumns.split(" ").length);
 const delta=event.key==="ArrowLeft"?-1:event.key==="ArrowRight"?1:event.key==="ArrowUp"?-columns:columns;
 const next=cards[current+delta];if(!next)return;event.preventDefault();next.querySelector<HTMLElement>(".game-card")?.focus();
});
gameGrid.addEventListener("playnux:open",e=>{const game=(e as CustomEvent).detail;if(game)void openDrawer(game);});
gameGrid.addEventListener("playnux:play",e=>{const game=(e as CustomEvent).detail;if(game)connection.action("launch",game.id);});
document.addEventListener("keydown",e=>{if(e.key==="Escape"){closeDrawer();return;}if(e.key==="/"&&!((e.target as HTMLElement)?.matches("input,textarea,[contenteditable=true]"))){e.preventDefault();search?.focus();}});
document.getElementById("details-play")?.addEventListener("click",()=>{const g=state.detailsGame;if(g)connection.action(g.is_installed?"launch":"install",g.id);});
document.getElementById("drawer-play")?.addEventListener("click",()=>{const g=state.selectedGame;if(g)connection.action(g.is_installed?"launch":"install",g.id);});
document.getElementById("details-favorite")?.addEventListener("click",()=>{const g=state.detailsGame;if(g)void connection.addGameData(g.id,{game:{favorite:!g.favorite}}).then(()=>reloadAll(false));});
document.getElementById("details-launch-options")?.addEventListener("click",()=>{const g=state.detailsGame;if(g)connection.action("properties",g.id);});
document.getElementById("drawer-launch-options")?.addEventListener("click",()=>{const g=state.selectedGame;if(g)connection.action("properties",g.id);});
document.getElementById("drawer-hide")?.addEventListener("click",()=>{const g=state.selectedGame;if(g)void hideGame(g);});
document.querySelectorAll<HTMLElement>("[data-close-drawer]").forEach(n=>n.addEventListener("click",closeDrawer));

const menuTrigger=document.getElementById("system-menu-trigger");
const menu=document.getElementById("system-menu-popover");
menuTrigger?.addEventListener("click",()=>{if(!menu)return;menu.hidden=!menu.hidden;menuTrigger.setAttribute("aria-expanded",String(!menu.hidden));});
const menuActions:Record<string,string>={"menu-sync-libraries":"syncAll","menu-metadata":"metadata","menu-plugins":"plugins","menu-settings":"settings","menu-updates":"updates","menu-big-picture":"enterBigPicture"};
for(const [id,action] of Object.entries(menuActions)){document.getElementById(id)?.addEventListener("click",()=>{if(menu)menu.hidden=true;if(action==="enterBigPicture")void enterBigPicture();else connection.action(action);});}
// Populate app-menu entries declared by installed plugins (for example
// "Emulator settings") so built-in plugins are reachable from the app menu.
void connection.getAppMenuActions().then((items)=>{
 const container=document.getElementById("system-menu-plugin-items");
 if(!container)return;
 container.replaceChildren();
 for(const item of items){
  const btn=document.createElement("button");
  btn.type="button";btn.className="menu-item";btn.textContent=item.label;
  btn.addEventListener("click",()=>{if(menu)menu.hidden=true;connection.action("pluginPage",undefined,{pluginId:item.pluginId,screenId:item.screenId});});
  container.append(btn);
 }
}).catch(()=>{});
document.getElementById("menu-add-game")?.addEventListener("click",()=>connection.action("addGame"));
document.getElementById("big-picture-open")?.addEventListener("click",()=>void enterBigPicture());
document.getElementById("notifications-open")?.addEventListener("click",()=>connection.action("notifications"));
document.addEventListener("click",event=>{if(menu&&!menu.hidden&&menuTrigger&&!menu.contains(event.target as Node)&&!menuTrigger.contains(event.target as Node)){menu.hidden=true;menuTrigger.setAttribute("aria-expanded","false");}});
connection.ready();
// This theme runs in a WebView iframe, so the native host cannot see the
// game's CSS custom-contextmenu marker. Handle right-clicks in this document
// and open the same plugin-aware menu as the row's three-dot button.
document.addEventListener("contextmenu", (event) => {
 const target = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-game-id]") : null;
 if (!target) { event.preventDefault(); return; }
 const gameID = target.dataset.gameId;
 const game = gameID ? state.visibleGames.find((item) => item.id === gameID) : undefined;
 event.preventDefault();
 if (game) void openLibraryRowMenu(target, game);
});
