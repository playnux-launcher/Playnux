import type { ThemeGame, ThemeGameData, ThemeGameQuery, ThemeGamePage } from "../../runtime/bridge";
import type { Game } from "../../../../bindings/github.com/playnux/core/game/models.js";
type Connection = ReturnType<typeof window.PlaynuxTheme.bridge.connect>;
let connection: Connection | null = null;
export function bridge(): Connection { if (!connection) connection = window.PlaynuxTheme.bridge.connect(); return connection; }
export function setConnection(value: Connection): void { connection = value; }
const native = (game: ThemeGame): Game => ({ ...game, plugin_id: game.pluginId, source: game.source, cover_image: game.cover, background_image: game.background, logo_image: game.logo, trailer_url: game.trailerUrl, is_installed: game.installed, release_date: game.releaseDate ?? "", release_year: game.releaseYear, last_activity: game.lastActivity ?? "", playtime: game.playtime, play_count: game.playCount, user_score: game.userScore, critic_score: game.criticScore, community_score: game.communityScore, install_size: game.installSize, capabilities: game.capabilities, operation: game.operation } as unknown as Game);
export async function GetGames(query: ThemeGameQuery): Promise<Omit<ThemeGamePage,"items"> & {items:Game[]}> { const page=await bridge().getGames(query); return {...page,items:page.items.map(native)}; }
export function GetGameData(id:string):Promise<ThemeGameData>{return bridge().getGameData(id)}
export function AddGameData(id:string,update:unknown):Promise<ThemeGameData>{return bridge().addGameData(id,update as never)}
export function Run(id:string,args:unknown):Promise<unknown>{return bridge().run(id,args)}
export function getGameActions(id:string){return bridge().getGameActions(id)}
export function openPluginPage(pluginId:string,screenId:string,gameId:string){return bridge().openPluginPage(pluginId,screenId,gameId)}
export async function AddPreferences(patch:{appearance?:{view_mode?:string}}):Promise<void>{if(patch.appearance?.view_mode)bridge().preferences.set("view_mode",patch.appearance.view_mode)}
