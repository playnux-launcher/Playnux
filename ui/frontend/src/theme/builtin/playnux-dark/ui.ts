export function byId<T extends HTMLElement = HTMLElement>(id: string): T {
 const element=document.getElementById(id); if(!element) throw new Error(`Required theme element #${id} is missing`); return element as T;
}
